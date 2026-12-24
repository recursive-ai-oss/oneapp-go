package oneapp

import (
	"context"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/internal/focusfixture"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
)

// A native page applies what a key press changed only after the press has been
// delivered. The layer it opens still has its focus by the time the next
// queued key is handled, before any timer runs.
func TestLayerFocusBeforeTheNextKey(t *testing.T) {
	for _, c := range []struct {
		name   string
		opener string
		key    keys.Key
		focus  string
	}{
		{"sheet", "#sheet-open", keys.KeyEnter, "#sheet-save"},
		{"navigation menu", "#nav button", keys.KeyArrowDown, "#nav a.item"},
	} {
		focusAfterKey(t, c.name, func() oneui.Component { return focusfixture.New() }, c.opener, c.key, c.focus)
	}
}

func focusAfterKey(t *testing.T, name string, root func() oneui.Component, opener string, key keys.Key, focus string) {
	t.Helper()
	app, err := New(WithHeadless(true), WithID("org.example.focus"), WithSize(800, 600), WithRoot(root))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Step(ctx, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	w := app.Main()
	id, ok := w.doc.Find(opener)
	if !ok {
		t.Fatalf("%s: no %s", name, opener)
	}
	w.doc.Page().Focus(w.doc.PageID(id), onerender.FocusOptions{})
	w.handle(event.Key{Key: key, Down: true})
	w.handle(event.Key{Key: key})
	want, _ := w.doc.Find(focus)
	if got := w.doc.ActiveElement(); want == 0 || got != want {
		t.Errorf("%s: focus is on node %d, want %s (node %d)", name, got, focus, want)
	}
}
