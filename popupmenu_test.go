package oneapp

import (
	"context"
	"slices"
	"testing"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneui/changeset"
)

// Items of every kind, a submenu walked by the keyboard, and the undo rows.
func TestShowMenu(t *testing.T) {
	app, w, step := stepped(t, WithHTML(`<p>page</p>`))
	n := 0
	w.UndoHistory().Record(undoStep(func() { n++ }))
	items := append([]menu.Item{
		{ID: "gone", Label: "Gone", Hidden: true},
		{ID: "off", Label: "Off", Disabled: true},
		{Kind: menu.Separator},
		{Label: "&Share", Children: []menu.Item{{ID: "mail", Label: "Mail"}, {ID: "link", Label: "Copy link", Shortcut: "Ctrl+L"}}},
	}, w.UndoMenuItems()...)
	var picked []string
	show := func() *PopupMenu {
		m, err := w.ShowMenu(items, changeset.Rect{X: 10, Y: 10}, func(id string) { picked = append(picked, id) })
		if err != nil {
			t.Fatal(err)
		}
		step()
		return m
	}
	top := func() *Window { return app.windows[len(app.windows)-1] }
	press := func(k ...keys.Key) {
		for _, key := range k {
			w.pressOn(top(), key)
			step()
		}
	}

	m := show()
	// Down skips the hidden, the disabled and the rule; Right opens the submenu.
	press(keys.KeyArrowDown, keys.KeyArrowRight)
	if got := app.OpenWindows(); got != 3 {
		t.Fatalf("%d windows with the submenu open", got)
	}
	press(keys.KeyArrowLeft)
	if !m.Open() || app.OpenWindows() != 2 {
		t.Fatalf("left: %d windows", app.OpenWindows())
	}
	// Enter opens the submenu on its first item, so one Down is the second.
	press(keys.KeyEnter, keys.KeyArrowDown, keys.KeyEnter)
	if m.Open() || app.OpenWindows() != 1 || !slices.Equal(picked, []string{"link"}) {
		t.Fatalf("picked %v, %d windows", picked, app.OpenWindows())
	}

	// The window answers Undo itself.
	m = show()
	press(keys.KeyArrowDown, keys.KeyArrowDown, keys.KeyEnter)
	if m.Open() || n != 1 || len(picked) != 1 {
		t.Fatalf("undo: open %v, undone %d, picked %v", m.Open(), n, picked)
	}
}

type undoStep func()

func (undoStep) Label() string { return "count" }
func (s undoStep) Undo() error { s(); return nil }
func (undoStep) Redo() error   { return nil }

func (w *Window) pressOn(target *Window, k keys.Key) {
	j := w.app.plat.Injector()
	j.Key(target.plat, k, true)
	j.Key(target.plat, k, false)
}

func TestStartTwiceOpensOneWindow(t *testing.T) {
	app, _, _ := stepped(t)
	if err := app.Start(context.Background()); err != nil || app.OpenWindows() != 1 {
		t.Fatal(err, app.OpenWindows())
	}
}

// A submenu opened from the keyboard starts on its first item, so Enter picks
// it, also after it was left and opened again.
func TestSubmenuFromKeyboard(t *testing.T) {
	for name, seq := range map[string][]keys.Key{
		"right":    {keys.KeyArrowDown, keys.KeyArrowRight, keys.KeyEnter},
		"enter":    {keys.KeyArrowDown, keys.KeyEnter, keys.KeyEnter},
		"reopened": {keys.KeyArrowDown, keys.KeyArrowRight, keys.KeyArrowLeft, keys.KeyArrowRight, keys.KeyEnter},
	} {
		t.Run(name, func(t *testing.T) {
			app, w, step := stepped(t, WithHTML(`<p>page</p>`))
			var picked []string
			if _, err := w.ShowMenu(shareMenu, changeset.Rect{X: 10, Y: 10}, func(id string) { picked = append(picked, id) }); err != nil {
				t.Fatal(err)
			}
			step()
			for _, k := range seq {
				w.pressOn(app.windows[len(app.windows)-1], k)
				step()
			}
			if !slices.Equal(picked, []string{"mail"}) || app.OpenWindows() != 1 {
				t.Errorf("picked %v, %d windows", picked, app.OpenWindows())
			}
		})
	}
}

// A press in the window a menu came from closes the menu and its submenu at
// once, with nothing picked; a press in the menu closes only the submenu.
func TestPressOutsideClosesMenus(t *testing.T) {
	app, w, step := stepped(t, WithHTML(`<p>page</p>`))
	var picked []string
	m, err := w.ShowMenu(shareMenu, changeset.Rect{X: 10, Y: 10}, func(id string) { picked = append(picked, id) })
	if err != nil {
		t.Fatal(err)
	}
	step()
	press := func(on *Window, x, y float32) {
		j := app.plat.Injector()
		j.PointerMove(on.plat, x, y)
		j.PointerButton(on.plat, event.ButtonLeft, true)
		j.PointerButton(on.plat, event.ButtonLeft, false)
		step()
	}
	for _, k := range []keys.Key{keys.KeyArrowDown, keys.KeyArrowRight} {
		w.pressOn(app.windows[len(app.windows)-1], k)
		step()
	}
	if app.OpenWindows() != 3 {
		t.Fatalf("%d windows with the submenu open", app.OpenWindows())
	}
	// The menu's padding: in the menu, on no item.
	press(m.Window(), 2, 2)
	if !m.Open() || app.OpenWindows() != 2 {
		t.Fatalf("press in the menu: %d windows", app.OpenWindows())
	}
	for _, k := range []keys.Key{keys.KeyArrowRight} {
		w.pressOn(m.Window(), k)
		step()
	}
	press(w, 700, 500)
	if m.Open() || app.OpenWindows() != 1 || picked != nil {
		t.Fatalf("press outside: open %v, %d windows, picked %v", m.Open(), app.OpenWindows(), picked)
	}
}

var shareMenu = []menu.Item{{Label: "Share", Children: []menu.Item{{ID: "mail", Label: "Mail"}, {ID: "link", Label: "Copy link"}}}}

// Where the system draws context menus the edit menu is its own: a right click
// opens it, a pick runs the row, and a menu closed for another changes nothing.
func TestSystemEditMenu(t *testing.T) {
	app, err := New(WithHeadless(true), appOption(func(c *config) { c.headlessMenus = true }),
		WithHTML(`<body style="margin:0"><input id="f" value="alpha beta" style="position:absolute;left:0;top:0;width:200px;height:30px">`))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	app.settle()
	w := app.Main()
	j := app.plat.Injector()
	click := func() {
		j.PointerMove(w.plat, 20, 15)
		j.PointerButton(w.plat, event.ButtonRight, true)
		j.PointerButton(w.plat, event.ButtonRight, false)
		app.settle()
	}
	row := func(label string) string {
		for _, it := range j.ContextMenu(w.plat) {
			if it.Label == label {
				return it.ID
			}
		}
		t.Fatalf("no %s in %v", label, j.ContextMenu(w.plat))
		return ""
	}
	click()
	if app.OpenWindows() != 1 || w.editState()["source"] != "native" {
		t.Fatalf("%d windows, %v", app.OpenWindows(), w.editState())
	}
	if !j.ChooseContextMenuItem(w.plat, row("Select All")) {
		t.Fatal("not chosen")
	}
	app.settle()
	if got := w.editState(); got["selectedText"] != "alpha beta" || got["menuOpen"] != false {
		t.Fatalf("after Select All: %v", got)
	}
	click()
	j.KeyPress(w.plat, keys.KeyEscape)
	app.settle()
	if w.editState()["menuOpen"] != false || j.ContextMenu(w.plat) != nil {
		t.Fatalf("after Escape: %v, %v", w.editState(), j.ContextMenu(w.plat))
	}
	// Closed by the program and opened again before the answer arrives.
	click()
	w.closeMenu()
	w.contextMenu(20, 15)
	app.settle()
	if !w.menuOpen() || j.ContextMenu(w.plat) == nil {
		t.Fatal("the second menu was forgotten")
	}
	if !j.ChooseContextMenuItem(w.plat, row("Copy")) {
		t.Fatal("not chosen")
	}
	app.settle()
	if got, _ := app.plat.Clipboard().Text(); got != "alpha beta" || w.menuOpen() {
		t.Fatalf("copied %q, menu open %v", got, w.menuOpen())
	}
}
