package markdown

import "strings"

// Align is the alignment of a table column.
type Align uint8

// The column alignments.
const (
	// AlignDefault is a column with no colon in its separator cell.
	AlignDefault Align = iota
	// AlignLeft is ":---".
	AlignLeft
	// AlignCenter is ":---:".
	AlignCenter
	// AlignRight is "---:".
	AlignRight
)

// String returns "left", "center", "right" or "" for the default.
func (a Align) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	}
	return ""
}

// Run is a piece of a table cell: text with the emphasis that applies to it.
type Run struct {
	// Text is the run's text without its markers.
	Text string
	// Bold and Italic report emphasis.
	Bold, Italic bool
	// Code reports a code span.
	Code bool
}

// Table is a pipe table ready to show as an HTML table.
type Table struct {
	// Header holds the cells of the first row.
	Header [][]Run
	// Aligns is the alignment of each column, from the separator row; it may
	// be shorter than a row.
	Aligns []Align
	// Body holds the remaining rows, without separator rows.
	Body [][][]Run
}

// MaxTableCells bounds the cells ParseTable reads, so a preview of a huge
// pasted table stays cheap.
const MaxTableCells = 1 << 14

// ParseTable reads the rows of a pipe table (the source lines, in order). When
// the second row is a separator it supplies the alignments; otherwise the
// first row is still the header and all alignments are default. Cells are the
// text between pipes, trimmed, with `code`, bold and italic as runs.
func ParseTable(rows []string) Table {
	var t Table
	if len(rows) == 0 {
		return t
	}
	cells := 0
	row := func(line string) [][]Run {
		parts := splitRow(line)
		if room := MaxTableCells - cells; len(parts) > room {
			parts = parts[:max(room, 0)]
		}
		cells += len(parts)
		out := make([][]Run, len(parts))
		for i, p := range parts {
			out[i] = CellRuns(p)
		}
		return out
	}
	t.Header = row(rows[0])
	next := 1
	if len(rows) >= 2 && isTableSeparator(rows[1]) {
		for _, c := range splitRow(rows[1]) {
			l, r := strings.HasPrefix(c, ":"), strings.HasSuffix(c, ":")
			switch {
			case l && r:
				t.Aligns = append(t.Aligns, AlignCenter)
			case r:
				t.Aligns = append(t.Aligns, AlignRight)
			case l:
				t.Aligns = append(t.Aligns, AlignLeft)
			default:
				t.Aligns = append(t.Aligns, AlignDefault)
			}
		}
		next = 2
	}
	for _, line := range rows[next:] {
		if isTableSeparator(line) {
			continue
		}
		if cells >= MaxTableCells {
			break
		}
		t.Body = append(t.Body, row(line))
	}
	return t
}

func splitRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// CellRuns splits the text of a table cell into runs, leaving out the syntax
// characters of code spans, bold and italic.
func CellRuns(text string) []Run {
	if text == "" {
		return nil
	}
	var in inline
	var runs []Run
	in.region(text, 0, len(text), func(from, to int, st Style) {
		if st&Delim != 0 || from == to {
			return
		}
		r := Run{Text: text[from:to], Bold: st&Bold != 0, Italic: st&Italic != 0, Code: st&Code != 0}
		if n := len(runs); n > 0 && runs[n-1].Bold == r.Bold && runs[n-1].Italic == r.Italic && runs[n-1].Code == r.Code {
			runs[n-1].Text += r.Text
			return
		}
		runs = append(runs, r)
	})
	return runs
}
