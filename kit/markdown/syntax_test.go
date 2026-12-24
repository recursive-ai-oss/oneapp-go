package markdown

import (
	"fmt"
	"strings"
	"testing"
)

// show renders the spans of line i as text with the style initials in
// brackets: plain text bare, styled text as {style:text}.
func show(src string, l Line) string {
	var b strings.Builder
	for _, s := range l.Spans {
		t := src[s.Start:s.End]
		if s.Style == 0 {
			b.WriteString(t)
			continue
		}
		fmt.Fprintf(&b, "{%s:%s}", styleName(s.Style), t)
	}
	return b.String()
}

func styleName(s Style) string {
	var n []string
	for _, p := range []struct {
		s Style
		n string
	}{{Bold, "b"}, {Italic, "i"}, {Code, "c"}, {CodeTick, "tick"}, {Comment, "cm"}, {CommentMarker, "mk"}, {Pipe, "pipe"}, {LinkText, "lt"}, {LinkURL, "lu"}, {Delim, "d"}} {
		if s&p.s != 0 {
			n = append(n, p.n)
		}
	}
	return strings.Join(n, "+")
}

func TestInlineHighlight(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"plain", "plain"},
		{"a **bold** b", "a {b+d:**}{b:bold}{b+d:**} b"},
		{"a __bold__ b", "a {b+d:__}{b:bold}{b+d:__} b"},
		{"*it* and _it_", "{i+d:*}{i:it}{i+d:*} and {i+d:_}{i:it}{i+d:_}"},
		{"***both***", "{b+i+d:***}{b+i:both}{b+i+d:***}"},
		{"`code`", "{tick+d:`}{c:code}{tick+d:`}"},
		{"snake_case_name", "snake_case_name"},
		{"2*3*4", "2*3*4"},
		{"**unclosed", "**unclosed"},
		{"`a*b*c`", "{tick+d:`}{c:a*b*c}{tick+d:`}"},
		{"**b `x` b**", "{b+d:**}{b:b }{b+tick+d:`}{b+c:x}{b+tick+d:`}{b: b}{b+d:**}"},
		{"see [docs](http://x.y/z) now", "see {lt:[docs]}{lu:(http://x.y/z)} now"},
		{"[no](has space)", "[no](has space)"},
		{"a >>note<< b", "a {mk:>>}{cm:note}{mk:<<} b"},
		{"x >>open", "x {mk:>>}{cm:open}"},
	} {
		ls := Parse(c.in)
		if len(ls) != 1 {
			t.Fatalf("%q: %d lines", c.in, len(ls))
		}
		if got := show(c.in, ls[0]); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestCodeSpanRuns(t *testing.T) {
	// The closer is the next backtick run; a shorter opener run is trimmed
	// from its left, a longer closer leaves its extra ticks plain.
	src := "``a`"
	got := show(src, Parse(src)[0])
	if want := "`{tick+d:`}{c:a}{tick+d:`}"; got != want {
		t.Errorf("%q: got %s want %s", src, got, want)
	}
	src = "`` x ``"
	if got, want := show(src, Parse(src)[0]), "{tick+d:``}{c: x }{tick+d:``}"; got != want {
		t.Errorf("%q: got %s want %s", src, got, want)
	}
}

func TestCommentSpansLines(t *testing.T) {
	src := "a >>one\ntwo\nthree<< b\n# not heading >>x"
	ls := Parse(src)
	want := []string{"a {mk:>>}{cm:one}", "{cm:two}", "{cm:three}{mk:<<} b", "# not heading {mk:>>}{cm:x}"}
	for i, w := range want {
		if got := show(src, ls[i]); got != w {
			t.Errorf("line %d: got %s want %s", i, got, w)
		}
	}
	// A line that starts inside a comment is not a heading or bullet.
	src = ">>start\n# h\n- b\n<<\n# real"
	ls = Parse(src)
	if ls[1].Kind != Paragraph || ls[2].Kind != Paragraph || ls[4].Kind != Heading {
		t.Errorf("kinds = %v %v %v", ls[1].Kind, ls[2].Kind, ls[4].Kind)
	}
}

func TestBlockKinds(t *testing.T) {
	src := "# h1\n###### h6\n####### seven\n#nospace\n- a\n  * b\n+ c\n-x\n> q\n>> c <<\ntext"
	want := []struct {
		k Kind
		l int
	}{{Heading, 1}, {Heading, 6}, {Paragraph, 0}, {Paragraph, 0}, {Bullet, 0}, {Bullet, 0}, {Bullet, 0}, {Paragraph, 0}, {Quote, 0}, {Paragraph, 0}, {Paragraph, 0}}
	ls := Parse(src)
	if len(ls) != len(want) {
		t.Fatalf("%d lines", len(ls))
	}
	for i, w := range want {
		if ls[i].Kind != w.k || ls[i].Level != w.l {
			t.Errorf("line %d: kind %d level %d, want %d %d", i, ls[i].Kind, ls[i].Level, w.k, w.l)
		}
	}
}

func TestFences(t *testing.T) {
	src := "a\n```go\nx := **1**\n# no\n```\n~~~\nlast\n"
	ls := Parse(src)
	kinds := []Kind{Paragraph, FenceOpen, CodeLine, CodeLine, FenceClose, FenceOpen, CodeLine, CodeLine}
	for i, k := range kinds {
		if ls[i].Kind != k {
			t.Errorf("line %d kind %d want %d", i, ls[i].Kind, k)
		}
	}
	if got := show(src, ls[2]); got != "x := **1**" {
		t.Errorf("code line is highlighted: %s", got)
	}
	if got := FenceBody(src, ls, 1); got != "x := **1**\n# no" {
		t.Errorf("body = %q", got)
	}
	// Unclosed fence: the rest of the document.
	if got := FenceBody(src, ls, 5); got != "last\n" {
		t.Errorf("unclosed body = %q", got)
	}
	if FenceBody(src, ls, 0) != "" || FenceBody(src, ls, 99) != "" {
		t.Error("non-fence lines have no body")
	}
}

func TestTables(t *testing.T) {
	src := "| a | b |\n|---|:-:|\n| 1 | `x|y` |\n\nlone | row\nx | y"
	ls := Parse(src)
	if ls[0].Table != TableRow|TableFirst || ls[1].Table != TableRow|TableSeparator || ls[2].Table != TableRow|TableLast {
		t.Fatalf("table flags %b %b %b", ls[0].Table, ls[1].Table, ls[2].Table)
	}
	if got := show(src, ls[0]); got != "{pipe:|} a {pipe:|} b {pipe:|}" {
		t.Errorf("pipes: %s", got)
	}
	// Pipes inside a code span are code, not table pipes.
	if got := show(src, ls[2]); !strings.Contains(got, "{c:x|y}") {
		t.Errorf("code pipe: %s", got)
	}
	if ls[4].Table != TableRow|TableFirst || ls[5].Table != TableRow|TableLast {
		t.Errorf("two single-pipe rows form a table: %b %b", ls[4].Table, ls[5].Table)
	}
	// One row alone is not a table.
	if ls := Parse("| a | b |\ntext"); ls[0].Table != 0 {
		t.Error("a single row is not a table")
	}
	// Rows inside a fence are not table rows.
	if ls := Parse("```\n| a | b |\n| c | d |\n```"); ls[1].Table != 0 {
		t.Error("table inside a fence")
	}
}

func TestParseTable(t *testing.T) {
	tb := ParseTable([]string{"| Name | Qty |", "|:--|--:|", "| **a** | `1` |", "| b | _2_ |"})
	if len(tb.Header) != 2 || tb.Header[0][0].Text != "Name" {
		t.Fatalf("header %+v", tb.Header)
	}
	if tb.Aligns[0] != AlignLeft || tb.Aligns[1] != AlignRight {
		t.Errorf("aligns %v", tb.Aligns)
	}
	if len(tb.Body) != 2 || !tb.Body[0][0][0].Bold || tb.Body[0][0][0].Text != "a" || !tb.Body[0][1][0].Code || !tb.Body[1][1][0].Italic {
		t.Errorf("body %+v", tb.Body)
	}
	// No separator: the first row is still the header.
	tb = ParseTable([]string{"a | b", "c | d"})
	if len(tb.Header) != 2 || len(tb.Body) != 1 || len(tb.Aligns) != 0 {
		t.Errorf("no separator: %+v", tb)
	}
	if ParseTable(nil).Header != nil {
		t.Error("empty")
	}
}

func TestHidden(t *testing.T) {
	ls := Parse("# a\nx\n## b\ny\n# c\nz")
	c := map[int]bool{0: true, 1: true, 9: true}
	h := Hidden(ls, c)
	want := []bool{false, true, true, true, false, false}
	for i := range want {
		if h[i] != want[i] {
			t.Errorf("hidden[%d] = %v", i, h[i])
		}
	}
	if len(c) != 1 || !c[0] {
		t.Errorf("stale entries not pruned: %v", c)
	}
	h = Hidden(ls, map[int]bool{2: true})
	if !h[3] || h[4] {
		t.Errorf("sub-heading section: %v", h)
	}
}

func TestParseCoversLines(t *testing.T) {
	src := "# t\n\n- **a** `b`\n>> c\n<< d\n"
	ls := Parse(src)
	if len(ls) != 6 {
		t.Fatalf("lines = %d", len(ls))
	}
	for _, l := range ls {
		at := l.Start
		for _, s := range l.Spans {
			if s.Start != at || s.End <= s.Start {
				t.Fatalf("gap or empty span in %+v", l)
			}
			at = s.End
		}
		if at != l.End {
			t.Fatalf("spans stop at %d, line ends at %d", at, l.End)
		}
	}
}

func TestLongLineBounded(t *testing.T) {
	src := strings.Repeat("**a ", MaxInlineBytes)
	ls := Parse(src)
	last := ls[0].Spans[len(ls[0].Spans)-1]
	if last.End != len(src) || last.Style != 0 {
		t.Errorf("tail past the limit stays plain: %+v", last)
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "# h\n- a\n```\ncode\n```\n| a | b |\n|-|-|\n| 1 | 2 |", ">>c<< **b** *i* `c` [l](u)", "``a`", "***", "_a_b_", "\x00\xff>>\n<<"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		ls := Parse(s)
		if len(ls) != strings.Count(s, "\n")+1 {
			t.Fatalf("lines = %d", len(ls))
		}
		for _, l := range ls {
			at := l.Start
			for _, sp := range l.Spans {
				if sp.Start != at || sp.End <= sp.Start || sp.End > l.End {
					t.Fatalf("bad span %+v in %+v", sp, l)
				}
				at = sp.End
			}
			if l.Start != l.End && at != l.End {
				t.Fatalf("spans end at %d, line at %d", at, l.End)
			}
		}
		rows := strings.Split(s, "\n")
		_ = ParseTable(rows)
		_ = CellRuns(s)
	})
}

func BenchmarkParse2000Lines(b *testing.B) {
	var sb strings.Builder
	for i := range 2000 {
		switch i % 10 {
		case 0:
			sb.WriteString("## Section heading\n")
		case 1, 2:
			sb.WriteString("- a **bold** item with `code` and a [link](http://example.com/x) and _emphasis_\n")
		case 3:
			sb.WriteString("```\n")
		case 4:
			sb.WriteString("code line := 1\n")
		case 5:
			sb.WriteString("```\n")
		case 6:
			sb.WriteString("| a | b | c |\n")
		case 7:
			sb.WriteString("| 1 | **2** | 3 |\n")
		default:
			sb.WriteString("Plain paragraph text with some *emphasis* and >>a comment<< in it, long enough to be typical.\n")
		}
	}
	src := sb.String()
	b.ReportAllocs()
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		if len(Parse(src)) < 2000 {
			b.Fatal("short")
		}
	}
}
