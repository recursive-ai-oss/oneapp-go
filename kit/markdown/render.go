package markdown

import (
	"strings"
)

// BlockKind is what a rendered block is.
type BlockKind uint8

// The rendered block kinds.
const (
	// BlockParagraph is running text; its lines keep their line breaks.
	BlockParagraph BlockKind = iota
	// BlockHeading is a heading; see [Block.Level].
	BlockHeading
	// BlockItem is one list item, bulleted or numbered; see [Block.Marker] and [Block.Depth].
	BlockItem
	// BlockQuote is one or more consecutive "> " lines.
	BlockQuote
	// BlockCode is a fenced code block; its text is [Block.Code].
	BlockCode
	// BlockTable is a pipe table; see [Block.Table].
	BlockTable
	// BlockRule is a line of three or more "-", "*" or "_".
	BlockRule
)

// Inline is a run of rendered text with the emphasis that applies to it.
type Inline struct {
	// Text is the text without its syntax characters.
	Text string
	// Bold, Italic and Code are the styles of the run.
	Bold, Italic, Code bool
	// URL is the destination when the run is link text, and "" otherwise.
	URL string
}

// Block is one block of a rendered document. Start and End delimit its source
// in the text given to [Render], so a selection of blocks maps back to the
// markdown it came from.
type Block struct {
	// Kind says what the block is.
	Kind BlockKind
	// Start and End are the byte offsets of the block in the source.
	Start, End int
	// Level is the heading level, 1 to 6.
	Level int
	// Depth is a list item's nesting depth, 0 for the outermost.
	Depth int
	// Marker is a list item's bullet ("•") or number ("1.").
	Marker string
	// Runs is the text of a paragraph, heading, item or quote.
	Runs []Inline
	// Code and Lang are a fenced block's body and its info string.
	Code, Lang string
	// Table is the table of a BlockTable.
	Table Table
}

// MaxBlocks bounds what Render reads: further blocks are left out, which
// keeps rendering of a pasted huge document cheap.
const MaxBlocks = 1 << 14

// Render reads src as markdown and returns its blocks in order, with the
// syntax characters gone: headings without their "#", list items with a bullet
// or number marker, links as link text with the destination, code fences as
// a body. It reads the same dialect [Parse] highlights, plus numbered lists
// ("1. item") and horizontal rules. It never fails; a line it does not
// recognise is a paragraph.
func Render(src string) []Block {
	lines := Parse(src)
	var out []Block
	for i := 0; i < len(lines) && len(out) < MaxBlocks; {
		l := lines[i]
		raw := src[l.Start:l.End]
		switch {
		case l.Kind == FenceOpen:
			j := i + 1
			for j < len(lines) && lines[j].Kind != FenceClose {
				j++
			}
			end := l.End
			if j < len(lines) {
				end = lines[j].End
			} else if len(lines) > 0 {
				end = lines[len(lines)-1].End
			}
			info := strings.TrimSpace(strings.TrimLeft(strings.TrimLeft(raw, " \t"), "`~"))
			out = append(out, Block{Kind: BlockCode, Start: l.Start, End: end, Code: FenceBody(src, lines, i), Lang: info})
			i = j + 1
		case l.Table&TableRow != 0:
			j := i
			var rows []string
			for j < len(lines) && lines[j].Table&TableRow != 0 {
				rows = append(rows, src[lines[j].Start:lines[j].End])
				j++
			}
			out = append(out, Block{Kind: BlockTable, Start: l.Start, End: lines[j-1].End, Table: ParseTable(rows)})
			i = j
		case l.Kind == Heading:
			text := strings.TrimSpace(raw[l.Level:])
			text = strings.TrimRight(text, "# ")
			out = append(out, Block{Kind: BlockHeading, Start: l.Start, End: l.End, Level: l.Level, Runs: InlineRuns(text)})
			i++
		case l.Kind == Bullet:
			indent, marker, _ := bulletPrefix(raw)
			out = append(out, Block{Kind: BlockItem, Start: l.Start, End: l.End, Depth: depthOf(indent), Marker: "•", Runs: InlineRuns(strings.TrimSpace(raw[len(indent)+len(marker):]))})
			i++
		case l.Kind == Quote:
			j := i
			var parts []string
			for j < len(lines) && lines[j].Kind == Quote {
				t := strings.TrimLeft(src[lines[j].Start:lines[j].End], " ")
				parts = append(parts, strings.TrimPrefix(strings.TrimPrefix(t, ">"), " "))
				j++
			}
			out = append(out, Block{Kind: BlockQuote, Start: l.Start, End: lines[j-1].End, Runs: InlineRuns(strings.Join(parts, "\n"))})
			i = j
		case strings.TrimSpace(raw) == "":
			i++
		default:
			if ind, num, rest, ok := orderedPrefix(raw); ok {
				out = append(out, Block{Kind: BlockItem, Start: l.Start, End: l.End, Depth: depthOf(ind), Marker: num, Runs: InlineRuns(rest)})
				i++
				break
			}
			if isRule(raw) {
				out = append(out, Block{Kind: BlockRule, Start: l.Start, End: l.End})
				i++
				break
			}
			j := i
			var parts []string
			for j < len(lines) && plainLine(src, lines[j]) {
				parts = append(parts, strings.TrimSpace(src[lines[j].Start:lines[j].End]))
				j++
			}
			out = append(out, Block{Kind: BlockParagraph, Start: l.Start, End: lines[j-1].End, Runs: InlineRuns(strings.Join(parts, "\n"))})
			i = j
		}
	}
	return out
}

// plainLine reports whether a line continues a paragraph: running text, not
// blank and not the start of another block.
func plainLine(src string, l Line) bool {
	if l.Kind != Paragraph || l.Table&TableRow != 0 {
		return false
	}
	raw := src[l.Start:l.End]
	if strings.TrimSpace(raw) == "" || isRule(raw) {
		return false
	}
	_, _, _, ok := orderedPrefix(raw)
	return !ok
}

func depthOf(indent string) int {
	n := 0
	for _, c := range indent {
		if c == '\t' {
			n += 2
		} else {
			n++
		}
	}
	return min(n/2, 6)
}

// orderedPrefix splits "  12. text" or "3) text" into its indent, "12." and
// text.
func orderedPrefix(line string) (indent, num, rest string, ok bool) {
	i := 0
	for i < len(line) && isSpace(line[i]) {
		i++
	}
	j := i
	for j < len(line) && j-i < 9 && line[j] >= '0' && line[j] <= '9' {
		j++
	}
	if j == i || j+1 >= len(line) || (line[j] != '.' && line[j] != ')') || line[j+1] != ' ' {
		return "", "", "", false
	}
	return line[:i], line[i : j+1], strings.TrimSpace(line[j+2:]), true
}

func isRule(raw string) bool {
	t := strings.TrimSpace(raw)
	if len(t) < 3 || (t[0] != '-' && t[0] != '*' && t[0] != '_') {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != t[0] && t[i] != ' ' {
			return false
		}
	}
	return strings.Count(t, string(t[0])) >= 3
}

// InlineRuns splits text into runs, leaving out the syntax characters of code
// spans, bold, italic and links: "[docs](https://x.org)" is a run "docs" whose
// URL is the destination. Line breaks stay in the text.
func InlineRuns(text string) []Inline {
	if text == "" {
		return nil
	}
	var in inline
	type seg struct {
		from, to int
		st       Style
	}
	var segs []seg
	in.region(text, 0, len(text), func(from, to int, st Style) {
		if from < to {
			segs = append(segs, seg{from, to, st})
		}
	})
	var runs []Inline
	var group []int // indexes in runs of the link text being read
	var url strings.Builder
	finish := func() {
		if len(group) == 0 {
			return
		}
		if last := &runs[group[len(group)-1]]; strings.HasSuffix(last.Text, "]") {
			last.Text = strings.TrimSuffix(last.Text, "]")
		}
		u := strings.TrimSuffix(strings.TrimPrefix(url.String(), "("), ")")
		for _, g := range group {
			runs[g].URL = u
		}
		group = nil
		url.Reset()
	}
	for _, s := range segs {
		t := text[s.from:s.to]
		switch {
		case s.st&Delim != 0:
		case s.st&LinkURL != 0:
			url.WriteString(t)
		case s.st&LinkText != 0:
			if len(group) == 0 {
				t = strings.TrimPrefix(t, "[")
			}
			runs = append(runs, Inline{Text: t, Bold: s.st&Bold != 0, Italic: s.st&Italic != 0, Code: s.st&Code != 0})
			group = append(group, len(runs)-1)
		default:
			finish()
			runs = append(runs, Inline{Text: t, Bold: s.st&Bold != 0, Italic: s.st&Italic != 0, Code: s.st&Code != 0})
		}
	}
	finish()
	// Drop empty runs and merge neighbours that look the same.
	out := runs[:0]
	for _, r := range runs {
		if r.Text == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Bold == r.Bold && out[n-1].Italic == r.Italic && out[n-1].Code == r.Code && out[n-1].URL == r.URL {
			out[n-1].Text += r.Text
			continue
		}
		out = append(out, r)
	}
	return out
}
