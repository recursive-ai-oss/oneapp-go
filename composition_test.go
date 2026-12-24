package oneapp

import (
	"testing"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

// The clause an input method is converting is underlined more heavily than
// the rest of the composition.
func TestCompositionTargetClause(t *testing.T) {
	ink := func(end int) (n int) {
		_, w, step := stepped(t, WithHTML(`<body style="margin:0"><input id=i style="font:24px sans-serif;width:300px">`))
		el, _ := w.doc.Ref().Query("#i")
		w.doc.Page().Focus(w.doc.PageID(el.ID()), onerender.FocusOptions{})
		w.handle(event.Composition{Text: "abcdef", CursorStart: 0, CursorEnd: end})
		step()
		img, err := w.rasterImage()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] < 128 {
				n++
			}
		}
		return n
	}
	if plain, target := ink(0), ink(3); target <= plain {
		t.Fatalf("dark pixels: %d with a target clause, %d without", target, plain)
	}
}

// The press that starts a composition is the input method's: its character is
// not also typed.
func TestKeyTakenByInputMethodTypesNothing(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<input id=i>`))
	el, _ := w.doc.Ref().Query("#i")
	w.doc.Page().Focus(w.doc.PageID(el.ID()), onerender.FocusOptions{})
	w.handle(event.Key{Key: keys.KeyN, Down: true, Processed: true})
	step()
	w.handle(event.Composition{Text: "ｎ", CursorStart: 1, CursorEnd: 1})
	w.handle(event.Key{Key: keys.KeyN})
	w.handle(event.Composition{CursorStart: -1, CursorEnd: -1})
	w.handle(event.Text{Text: "ん"})
	step()
	if st, _ := w.doc.Page().State(w.doc.PageID(el.ID())); st.Value != "ん" {
		t.Fatalf("value = %q, want %q", st.Value, "ん")
	}
}
