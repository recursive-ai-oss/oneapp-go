package oneapp

// Where the characters of a page's text are, for reading by line and for the
// rectangle of a character, from the glyphs the page laid out.

import (
	"slices"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
)

// textPiece is what one line shows of one text node: its characters and the x
// coordinates between them.
type textPiece struct {
	text  []rune
	box   a11y.Rect
	edges []float64 // len(text)+1
}

// pieceOf reads a fragment's characters from its glyphs: box is where it is in
// the window and scale turns the page's pixels into the window's. A glyph
// cluster of several characters, a ligature, is shared out evenly.
func pieceOf(f *onerender.Fragment, box a11y.Rect, scale float64) textPiece {
	p := textPiece{text: []rune(f.Text), box: box, edges: make([]float64, utf8.RuneCountInString(f.Text)+1)}
	type cluster struct {
		at     int // byte offset in the text
		x0, x1 float64
		rtl    bool
	}
	var clusters []cluster
	pen := box.X
	for _, run := range f.Runs {
		for i, c := range run.Clusters {
			if i >= len(run.Advances) || c < 0 || c >= len(f.Text) {
				break
			}
			next := pen + run.Advances[i]*scale
			if n := len(clusters); n > 0 && clusters[n-1].at == c {
				clusters[n-1].x1 = next
			} else {
				clusters = append(clusters, cluster{c, pen, next, run.RTL})
			}
			pen = next
		}
	}
	slices.SortFunc(clusters, func(a, b cluster) int { return a.at - b.at })
	rune0, last := 0, box.X
	for i, c := range clusters {
		end := len(f.Text)
		if i+1 < len(clusters) {
			end = clusters[i+1].at
		}
		n := utf8.RuneCountInString(f.Text[c.at:end])
		from, to := c.x0, c.x1
		if c.rtl {
			from, to = to, from
		}
		for k := 0; k < n && rune0 < len(p.text); k++ {
			p.edges[rune0] = from + (to-from)*float64(k)/float64(n)
			rune0++
		}
		last = to
	}
	for ; rune0 < len(p.edges); rune0++ {
		p.edges[rune0] = last
	}
	return p
}

// linesOf lays a node's text over the pieces the page shows of it. The text
// has white space collapsed and the pieces may have their case transformed;
// where the two cannot be matched, nothing is said.
func linesOf(text string, pieces []textPiece) []a11y.TextLine {
	t := []rune(text)
	type place struct {
		line     int
		from, to float64
		ok       bool
	}
	at := make([]place, len(t))
	var lines []a11y.TextLine
	j := 0
	for _, p := range pieces {
		mid := p.box.Y + p.box.Height/2
		if n := len(lines); n == 0 || mid < lines[n-1].Bounds.Y || mid >= lines[n-1].Bounds.Y+lines[n-1].Bounds.Height {
			lines = append(lines, a11y.TextLine{Bounds: p.box})
		} else {
			lines[n-1].Bounds = cover(lines[n-1].Bounds, p.box)
		}
		for i, r := range p.text {
			for j < len(t) && !sameRune(t[j], r) && unicode.IsSpace(t[j]) && !unicode.IsSpace(r) {
				j++
			}
			if j < len(t) && sameRune(t[j], r) {
				at[j] = place{len(lines) - 1, p.edges[i], p.edges[i+1], true}
				j++
			} else if !unicode.IsSpace(r) {
				return nil
			}
		}
	}
	if len(lines) == 0 {
		return nil // the text is not shown
	}
	// A character no piece shows, a space a line was wrapped at, ends the line
	// before it.
	line, x := 0, lines[0].Bounds.X
	for i := range at {
		if at[i].ok {
			line, x = at[i].line, at[i].to
		} else {
			at[i] = place{line: line, from: x, to: x}
		}
	}
	var out []a11y.TextLine
	for start := 0; start < len(t); {
		end := start + 1
		for end < len(t) && at[end].line == at[start].line {
			end++
		}
		l := lines[at[start].line]
		// A line feed after a line feed is a line of its own, which shows
		// nothing: it stands below the line before it.
		for from, blank := start, 0; from < end; blank++ {
			to := from + 1
			for to < end && !(t[to] == '\n' && t[to-1] == '\n') {
				to++
			}
			part := l
			part.Start, part.End, part.Edges = from, to, make([]float64, 0, to-from+1)
			for i := from; i < to; i++ {
				part.Edges = append(part.Edges, at[i].from)
			}
			part.Edges = append(part.Edges, at[to-1].to)
			if blank > 0 {
				x := part.Bounds.X
				part.Bounds.Y += float64(blank) * part.Bounds.Height
				part.Bounds.Width = 0
				for i := range part.Edges {
					part.Edges[i] = x
				}
			}
			out = append(out, part)
			from = to
		}
		start = end
	}
	return out
}

func sameRune(a, b rune) bool {
	return a == b || unicode.ToLower(a) == unicode.ToLower(b) || unicode.IsSpace(a) && unicode.IsSpace(b)
}
