package markdown

import (
	"fmt"
	"strings"
	"testing"
)

func runsText(rs []Inline) string {
	var b strings.Builder
	for _, r := range rs {
		switch {
		case r.URL != "":
			fmt.Fprintf(&b, "<%s|%s>", r.Text, r.URL)
		case r.Code:
			fmt.Fprintf(&b, "`%s`", r.Text)
		case r.Bold && r.Italic:
			fmt.Fprintf(&b, "{bi %s}", r.Text)
		case r.Bold:
			fmt.Fprintf(&b, "{b %s}", r.Text)
		case r.Italic:
			fmt.Fprintf(&b, "{i %s}", r.Text)
		default:
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

func TestInlineRuns(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                         "plain",
		"a **bold** and *it* and `c`":   "a {b bold} and {i it} and `c`",
		"***both***":                    "{bi both}",
		"see [the docs](https://x.org)": "see <the docs|https://x.org>",
		"[**b** link](u) tail":          "<b|u>< link|u> tail",
		"[no url] here":                 "[no url] here",
	} {
		got := runsText(InlineRuns(in))
		if got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestRender(t *testing.T) {
	src := "# Title\n\nFirst line\nsecond **line**.\n\n- one\n  - nested [l](u)\n1. first\n\n> quoted\n> more\n\n```go\nx := 1\n```\n\n| a | b |\n|---|:-:|\n| 1 | 2 |\n\n---\ntail"
	var got []string
	for _, b := range Render(src) {
		s := fmt.Sprintf("%d:%s", b.Kind, runsText(b.Runs))
		switch b.Kind {
		case BlockHeading:
			s = fmt.Sprintf("h%d:%s", b.Level, runsText(b.Runs))
		case BlockItem:
			s = fmt.Sprintf("item%d%s:%s", b.Depth, b.Marker, runsText(b.Runs))
		case BlockCode:
			s = fmt.Sprintf("code(%s):%q", b.Lang, b.Code)
		case BlockTable:
			s = fmt.Sprintf("table %d+%d %v", len(b.Table.Header), len(b.Table.Body), b.Table.Aligns)
		}
		got = append(got, s)
		if src[b.Start:b.End] == "" {
			t.Errorf("block %q has no source", s)
		}
	}
	want := []string{"h1:Title", "0:First line\nsecond {b line}.", "item0•:one", "item1•:nested <l|u>", "item01.:first", "3:quoted\nmore",
		`code(go):"x := 1"`, "table 2+1 [ center]", "6:", "0:tail"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("blocks:\n got %q\nwant %q", got, want)
	}
}

func FuzzRender(f *testing.F) {
	f.Add("# a\n- b\n1. c\n> d\n```x\ne\n| a |\n|-|\n[l](u) **b")
	f.Add("[[[](((\n***\n~~~\n>>x\n")
	f.Fuzz(func(t *testing.T, src string) {
		last := 0
		for _, b := range Render(src) {
			if b.Start < last || b.End < b.Start || b.End > len(src) {
				t.Fatalf("block range %d..%d after %d, len %d", b.Start, b.End, last, len(src))
			}
			last = b.End
		}
	})
}

func BenchmarkRender(b *testing.B) {
	src := strings.Repeat("## Heading\n\nSome **bold** text with a [link](u) and `code`.\n\n- item one\n- item two\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n", 200)
	if len(Render(src)) == 0 {
		b.Fatal("no blocks")
	}
	b.ReportAllocs()
	for b.Loop() {
		Render(src)
	}
}
