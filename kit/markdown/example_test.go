package markdown_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/kit/markdown"
)

// Parse classifies each source line and splits it into styled spans that
// together cover it, so an editor can show the source with its styling in place.
func ExampleParse() {
	src := "## Title\n- **bold** item"
	lines := markdown.Parse(src)
	fmt.Println(lines[0].Kind == markdown.Heading, lines[0].Level, lines[1].Kind == markdown.Bullet)
	for _, sp := range lines[1].Spans {
		if sp.Style&markdown.Bold != 0 {
			fmt.Printf("bold: %q\n", src[sp.Start:sp.End])
		}
	}
	// Output:
	// true 2 true
	// bold: "**"
	// bold: "bold"
	// bold: "**"
}

// An Editor holds the text, the selection and the undo history. Enter in a
// bullet continues the list; consecutive typing is one undo step.
func ExampleEditor() {
	e := markdown.NewEditor("- one")
	e.Newline()
	e.Insert("two")
	fmt.Printf("%q\n", e.Text())
	e.Undo()
	fmt.Printf("%q undo=%v redo=%v\n", e.Text(), e.CanUndo(), e.CanRedo())
	// Output:
	// "- one\n- two"
	// "- one\n- " undo=true redo=true
}

// ParseTable reads the rows of a pipe table, with the alignment of its columns.
func ExampleParseTable() {
	t := markdown.ParseTable([]string{"| Name | Qty |", "|:--|--:|", "| Apple | 3 |"})
	fmt.Println(len(t.Header), "columns,", len(t.Body), "body row, aligns:", len(t.Aligns))
	// Output: 2 columns, 1 body row, aligns: 2
}
