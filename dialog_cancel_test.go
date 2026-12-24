package oneapp

import (
	"testing"

	"recursiveai.org/go/onerender"
)

// A cancel handler refuses every close request, with no input in between.
func TestModalDialogRefusesEveryCloseRequest(t *testing.T) {
	_, w := headlessPage(t, `<dialog id="d">stay</dialog>`)
	n, err := w.doc.Ref().Query("#d")
	if err != nil {
		t.Fatal(err)
	}
	p, id := w.doc.Page(), w.doc.PageID(n.ID())
	p.AddEventListener(id, "cancel", func(e *onerender.Event) { e.PreventDefault() }, onerender.ListenerOptions{})
	if err := w.doc.ShowModal(n.ID()); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		_ = w.doc.Guard(func() { p.RequestClose() })
		if !p.InTopLayer(id) {
			t.Fatalf("closed by request %d", i+1)
		}
	}
}
