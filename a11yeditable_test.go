package oneapp

import (
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
)

// An editing host is a multiline text box to assistive technology, with the
// text the page holds now.
func TestEditingHostIsATextArea(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body><div id="ce" contenteditable="true">editable words</div><p>after</p>`))
	find := func() (n a11y.Node) {
		for _, x := range w.buildSnapshot().nodes {
			if x.Role == a11y.RoleTextArea {
				n = x
			}
		}
		return n
	}
	if n := find(); n.Value != "editable words" || n.States&a11y.StateMultiline == 0 {
		t.Fatalf("%+v", n)
	}
	id, _ := w.Page().Find("#ce")
	w.doc.Focus(id)
	w.injector().Text(w.plat, "x")
	step()
	if n := find(); n.Value == "editable words" {
		t.Errorf("the typed text is not there: %q", n.Value)
	}
}
