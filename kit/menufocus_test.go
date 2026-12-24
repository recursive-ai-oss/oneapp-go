package kit_test

import (
	"testing"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui/changeset"
)

// A menu has focus on its first item as soon as it is open (WAI-ARIA Authoring
// Practices, menu and menubar), so a key pressed at once reaches the item. The
// context here has no scheduler: no timer can be what moves the focus.
func TestContextMenuFocusesFirstItemOnOpen(t *testing.T) {
	var got string
	m := &kit.ContextMenu{Label: "Page", OnSelect: func(v string) { got = v },
		Items: []kit.ActionItem{{Value: "back", Label: "Back"}, {Value: "forward", Label: "Forward", Disabled: true}, {Value: "reload", Label: "Reload"}}}
	doc, _ := mount(m)
	if _, err := doc.Dispatch(".context > div", changeset.Event{Type: "keydown", Key: "F10", Modifiers: changeset.ModShift}); err != nil {
		t.Fatal(err)
	}
	doc.Press("ArrowDown", 0)
	doc.Press("Enter", 0)
	if got != "reload" {
		t.Fatalf("chose %q, want reload", got)
	}
}

func TestMenubarFocusesFirstItemOnOpenAndSwitch(t *testing.T) {
	var got string
	m := &kit.Menubar{Label: "Application", OnSelect: func(v string) { got = v }, Menus: []kit.MenubarMenu{
		{ID: "file", Title: "File", Items: []kit.ActionItem{{Value: "new", Label: "New"}}},
		{ID: "edit", Title: "Edit", Items: []kit.ActionItem{{Value: "undo", Label: "Undo"}}}}}
	doc, _ := mount(m)
	if err := doc.PressOn("[aria-controls=file]", "Enter", 0); err != nil {
		t.Fatal(err)
	}
	doc.Press("ArrowRight", 0)
	doc.Press("Enter", 0)
	if got != "undo" {
		t.Fatalf("chose %q, want undo", got)
	}
}
