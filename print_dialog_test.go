package oneapp

import (
	"bytes"
	"context"
	"testing"

	"recursiveai.org/go/oneplatform/shell"
)

// What the dialog chose decides the paper the page is laid out on, and a
// printer that takes pictures gets one of the whole sheet.
func TestPrintChosenPaper(t *testing.T) {
	_, w := headlessPage(t, `<p>printed</p>`)
	var pdf []byte
	r, err := w.printChosen(context.Background(), shell.PrintSettings{PaperWidth: 612, PaperHeight: 792, Landscape: true},
		func(_ context.Context, d shell.PrintDocument) (shell.PrintResult, error) {
			pdf = d.PDF
			picture, err := d.Render(0, 96)
			if err != nil {
				t.Fatal(err)
			}
			if got := picture.Bounds().Size(); got.X != 1056 || got.Y != 816 {
				t.Error("sheet", got)
			}
			inked := false
			for y := range 200 {
				for x := range 400 {
					if r, _, _, a := picture.At(x, y).RGBA(); a > 0x8000 && r < 0x8000 {
						inked = true
					}
				}
			}
			if !inked {
				t.Error("the sheet is blank")
			}
			return shell.PrintResult{Pages: d.Pages}, nil
		})
	if err != nil || r.Pages != 1 || r.Paper != (Paper{1056, 816}) {
		t.Fatal(r, err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Error("no PDF")
	}
}
