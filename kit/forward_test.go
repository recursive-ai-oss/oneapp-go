package kit_test

import (
	"testing"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui/changeset"
)

// The shortcut works wherever focus is, so it listens on the window.
func TestSidebarShortcutOnWindow(t *testing.T) {
	s := &kit.Sidebar{Label: "Main"}
	doc, ctx := mount(s)
	doc.RaiseOnWindow(changeset.Event{Type: "keydown", Key: "b", Modifiers: changeset.ModControl})
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if n, _ := doc.Query("[data-state=collapsed]"); n == nil {
		t.Fatal("Ctrl+B on the window did not toggle the sidebar")
	}
}

// The window is listened to only while the handle is held.
func TestResizableDragListensWhileHeld(t *testing.T) {
	r := &kit.Resizable{Size: 50, Label: "Width"}
	doc, ctx := mount(r)
	if doc.WindowListens("pointermove") {
		t.Fatal("listening before the drag")
	}
	_, _ = doc.Dispatch("[role=separator]", changeset.Event{Type: "pointerdown"})
	_ = ctx.Commit()
	if !doc.WindowListens("pointermove") {
		t.Fatal("not listening while held")
	}
	doc.RaiseOnWindow(changeset.Event{Type: "pointerup"})
	_ = ctx.Commit()
	if doc.WindowListens("pointermove") {
		t.Fatal("still listening after release")
	}
}
