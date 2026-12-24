package kit

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/oneuitest"
)

// benchDoc is a 2,000-line document with the mix of syntax a long note has.
func benchDoc() string {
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
	return strings.TrimSuffix(sb.String(), "\n")
}

// BenchmarkMarkdownKeystroke measures one typed character in a 2,000-line
// document, from the input event to the change set applied to the reference
// document: the component's share of the keystroke-to-change path, without
// layout or painting.
func BenchmarkMarkdownKeystroke(b *testing.B) {
	ed := &MarkdownEditor{Value: benchDoc()}
	page := oneuitest.Mount(b, ed)
	if err := page.Doc.Focus(".sink"); err != nil {
		b.Fatal(err)
	}
	if err := page.Ctx.Commit(); err != nil {
		b.Fatal(err)
	}
	ed.Select(300, 300)
	page.Ctx.Commit()
	start := len(ed.Text())
	b.ReportAllocs()
	for b.Loop() {
		if err := page.Doc.Input(".sink", "x", false); err != nil {
			b.Fatal(err)
		}
		if err := page.Ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
	if got := len(ed.Text()) - start; got != b.N {
		b.Fatalf("typed %d characters, text grew by %d", b.N, got)
	}
}

// BenchmarkMarkdownEnterInList measures a structural edit (Enter on a bullet
// line, which adds a row) in the same document.
func BenchmarkMarkdownEnterInList(b *testing.B) {
	ed := &MarkdownEditor{Value: benchDoc()}
	page := oneuitest.Mount(b, ed)
	if err := page.Doc.Focus(".sink"); err != nil {
		b.Fatal(err)
	}
	ed.Select(120, 120)
	page.Ctx.Commit()
	b.ReportAllocs()
	for b.Loop() {
		if err := page.Doc.PressOn(".sink", "Enter", changeset.Modifiers(0)); err != nil {
			b.Fatal(err)
		}
		if err := page.Ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkMarkdownMount measures the first build of a 2,000-line document.
func BenchmarkMarkdownMount(b *testing.B) {
	doc := benchDoc()
	b.ReportAllocs()
	for b.Loop() {
		oneuitest.Mount(b, &MarkdownEditor{Value: doc})
	}
}
