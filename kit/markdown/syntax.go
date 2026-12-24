// Package markdown is the text model behind the kit's markdown editor: a
// line-oriented highlighter and an editing buffer with undo, bullet-aware
// commands and selection. It has no user-interface code, so it runs the same
// natively and in the browser and is tested without a window.
//
// The highlighter ([Parse]) does not build a document tree. It classifies each
// line (heading, bullet, quote, fence, table row) and splits it into styled
// spans that together cover the line, so an editor can show the source text
// with styling in place. Offsets are byte offsets into the source, always on
// rune boundaries.
package markdown

import (
	"strings"
)

// Style is a set of inline styles of a span.
type Style uint16

// The inline styles. A span has any combination.
const (
	// Bold is **text** or __text__ (and ***text***, with Italic).
	Bold Style = 1 << iota
	// Italic is *text* or _text_.
	Italic
	// Code is the body of an inline code span.
	Code
	// CodeTick is a backtick run that opens or closes an inline code span.
	CodeTick
	// Comment is the body of a >>comment<<.
	Comment
	// CommentMarker is a ">>" or "<<" that opens or closes a comment.
	CommentMarker
	// Pipe is a table pipe outside any other styled text.
	Pipe
	// LinkText is the [text] of an inline link.
	LinkText
	// LinkURL is the (destination) of an inline link.
	LinkURL
	// Delim marks the syntax characters of inline code and emphasis, which
	// a rendering of the text (a table preview) leaves out.
	Delim
)

// Kind is what a line is.
type Kind uint8

// The line kinds.
const (
	// Paragraph is any line with no block syntax.
	Paragraph Kind = iota
	// Heading is "# " to "###### " followed by text; see Line.Level.
	Heading
	// Bullet is "-", "*" or "+" and a space, after optional indent.
	Bullet
	// Quote is "> " after up to three spaces.
	Quote
	// FenceOpen is the line that opens a fenced code block.
	FenceOpen
	// FenceClose is the line that closes one.
	FenceClose
	// CodeLine is a line inside a fenced code block.
	CodeLine
)

// Table roles of a line, a bit set in [Line.Table].
const (
	// TableRow marks a row of a pipe table.
	TableRow uint8 = 1 << iota
	// TableSeparator marks the "|---|---|" row.
	TableSeparator
	// TableFirst marks the first row of a table.
	TableFirst
	// TableLast marks the last row of a table.
	TableLast
)

// Span is a styled run of one line: src[Start:End].
type Span struct {
	// Start and End are the byte offsets of the span in the source.
	Start, End int
	// Style is how to draw it.
	Style Style
}

// Line is one source line, without its newline.
type Line struct {
	// Start and End delimit the line in the source.
	Start, End int
	Kind       Kind
	// Level is the heading level, 1 to 6, for a Heading and 0 otherwise.
	Level int
	// Table is a set of TableRow, TableSeparator, TableFirst and TableLast.
	Table uint8
	// Spans cover [Start, End) in order with no gaps; an empty line has none.
	Spans []Span
}

// MaxInlineBytes bounds the inline highlighting of one line: bytes beyond it
// stay plain, which keeps the highlighter linear in the document size even for
// adversarial lines.
const MaxInlineBytes = 2048

// Parse highlights src. A source of n lines gives n Lines (an empty source
// gives one empty line), so Lines[i] is line i of strings.Split(src, "\n").
func Parse(src string) []Line {
	lines := make([]Line, 0, strings.Count(src, "\n")+1)
	var in inline
	inComment, inCode := false, false
	for start := 0; ; {
		end := len(src)
		if i := strings.IndexByte(src[start:], '\n'); i >= 0 {
			end = start + i
		}
		raw := src[start:end]
		l := Line{Start: start, End: end}
		switch {
		case isFence(raw):
			if !inCode {
				l.Kind = FenceOpen
			} else {
				l.Kind = FenceClose
			}
			inCode = !inCode
			l.Spans = plainSpan(start, end)
		case inCode:
			l.Kind = CodeLine
			l.Spans = plainSpan(start, end)
		default:
			if !inComment {
				l.Kind, l.Level = blockKind(raw)
			}
			l.Spans, inComment = in.line(src, start, end, inComment)
		}
		lines = append(lines, l)
		if end == len(src) {
			break
		}
		start = end + 1
	}
	markTables(src, lines)
	return lines
}

func plainSpan(a, b int) []Span {
	if a == b {
		return nil
	}
	return []Span{{a, b, 0}}
}

// isFence reports whether the line opens or closes a fenced code block: three
// backticks or tildes after optional white space (CommonMark fenced code
// blocks, without the indent limit, as editors of loose notes expect).
func isFence(raw string) bool {
	t := strings.TrimLeft(raw, " \t")
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

func blockKind(raw string) (Kind, int) {
	n := 0
	for n < len(raw) && n < 7 && raw[n] == '#' {
		n++
	}
	if n >= 1 && n <= 6 && n < len(raw) && raw[n] == ' ' {
		return Heading, n
	}
	if _, _, ok := bulletPrefix(raw); ok {
		return Bullet, 0
	}
	t := strings.TrimLeft(raw, " ")
	if len(raw)-len(t) <= 3 && strings.HasPrefix(t, ">") && (len(t) == 1 || t[1] == ' ') {
		return Quote, 0
	}
	return Paragraph, 0
}

// bulletPrefix splits a bullet line into its indent (white space) and marker
// ("-", "*" or "+" and one space). ok is false for any other line.
func bulletPrefix(line string) (indent, marker string, ok bool) {
	i := 0
	for i < len(line) && isSpace(line[i]) {
		i++
	}
	if i+2 <= len(line) && (line[i] == '-' || line[i] == '*' || line[i] == '+') && line[i+1] == ' ' {
		return line[:i], line[i : i+2], true
	}
	return "", "", false
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\f' || b == '\v' }

// isTableRow reports whether a line looks like a row of a pipe table: it has a
// pipe, at least three characters once trimmed, and either two pipes or one
// pipe between two non-blank characters.
func isTableRow(line string) bool {
	t := strings.TrimSpace(line)
	if len(t) < 3 || !strings.Contains(t, "|") {
		return false
	}
	if strings.Count(t, "|") >= 2 {
		return true
	}
	i := strings.IndexByte(t, '|')
	return strings.TrimSpace(t[:i]) != "" && strings.TrimSpace(t[i+1:]) != ""
}

// isTableSeparator reports whether a line is the "---|:---:" row under a table
// header: only pipes, dashes, colons and white space, with at least one dash.
func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if !strings.Contains(t, "|") || !strings.Contains(t, "-") {
		return false
	}
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case ' ', '\t', ':', '-', '|':
		default:
			return false
		}
	}
	return true
}

// markTables flags runs of two or more table rows outside code blocks and
// splits the unstyled text of those rows around their pipes.
func markTables(src string, lines []Line) {
	run := -1
	for i := 0; i <= len(lines); i++ {
		if i < len(lines) && isRowAt(src, lines, i) {
			if run < 0 {
				run = i
			}
			continue
		}
		if run >= 0 && i-run >= 2 {
			for k := run; k < i; k++ {
				lines[k].Table = TableRow
				if isTableSeparator(src[lines[k].Start:lines[k].End]) {
					lines[k].Table |= TableSeparator
				}
				lines[k].Spans = splitPipes(src, lines[k].Spans)
			}
			lines[run].Table |= TableFirst
			lines[i-1].Table |= TableLast
		}
		run = -1
	}
}

func isRowAt(src string, lines []Line, k int) bool {
	l := lines[k]
	return l.Kind != CodeLine && l.Kind != FenceOpen && l.Kind != FenceClose && isTableRow(src[l.Start:l.End])
}

func splitPipes(src string, spans []Span) []Span {
	out := make([]Span, 0, len(spans)+2)
	for _, s := range spans {
		if s.Style != 0 || !strings.Contains(src[s.Start:s.End], "|") {
			out = append(out, s)
			continue
		}
		a := s.Start
		for i := s.Start; i < s.End; i++ {
			if src[i] != '|' {
				continue
			}
			if a < i {
				out = append(out, Span{a, i, 0})
			}
			out = append(out, Span{i, i + 1, Pipe})
			a = i + 1
		}
		if a < s.End {
			out = append(out, Span{a, s.End, 0})
		}
	}
	return out
}

// FenceBody returns the text between the fence that opens at line open and the
// next fence, exclusive, or the rest of the document when it is not closed.
// It is "" when line open is not a fence.
func FenceBody(src string, lines []Line, open int) string {
	if open < 0 || open >= len(lines) || lines[open].Kind != FenceOpen {
		return ""
	}
	end := len(lines)
	for i := open + 1; i < len(lines); i++ {
		if lines[i].Kind == FenceClose {
			end = i
			break
		}
	}
	if open+1 >= end {
		return ""
	}
	return src[lines[open+1].Start:lines[end-1].End]
}

// Hidden reports, for each line, whether a collapsed heading hides it: the
// lines below a collapsed heading up to the next heading of the same or a
// shallower level. collapsed holds line indexes; entries that are no longer
// headings are removed from it.
func Hidden(lines []Line, collapsed map[int]bool) []bool {
	hidden := make([]bool, len(lines))
	for idx := range collapsed {
		if idx < 0 || idx >= len(lines) || lines[idx].Kind != Heading {
			delete(collapsed, idx)
			continue
		}
		lvl := lines[idx].Level
		for j := idx + 1; j < len(lines); j++ {
			if lines[j].Kind == Heading && lines[j].Level <= lvl {
				break
			}
			hidden[j] = true
		}
	}
	return hidden
}
