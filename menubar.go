package oneapp

import (
	"runtime"
	"slices"
	"strings"

	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/menu"
)

// menuBar is a window's menu bar: the program's menus and, on Linux, the
// object that serves them to the desktop's global menu.
type menuBar struct {
	menus     []menu.Menu
	onItem    func(id string)
	served    bool // Linux, while the global menu has it
	shown     bool
	listeners listen.List[func(shown bool)]
}

// SetMenuBar gives the window a menu bar, replacing any earlier one; no menus
// removes it. onItem, which may be nil, is called on the UI goroutine with the
// ID of a chosen item. Call SetMenuBar again to change a label, a check mark or
// whether an item is enabled.
//
// Windows and macOS show the menus in their own menu bar, where a shortcut runs
// its item. On Linux they go to the desktop's global menu (KDE Plasma's panel
// widget or titlebar button), which shows a shortcut without running it. Where
// there is no global menu the menus are kept and SetMenuBar still succeeds:
// ask [Window.MenuBarShown] and draw the bar in the page while it is false.
// Call it on the UI goroutine.
func (w *Window) SetMenuBar(menus []menu.Menu, onItem func(id string)) error {
	if w.closed {
		return ErrClosed
	}
	if nativeShell() && !w.app.cfg.Headless {
		if err := w.plat.SetMenuBar(menus); err != nil {
			return err
		}
	}
	w.menu.menus, w.menu.onItem = cloneMenus(menus), onItem
	w.attachMenuBar(false)
	return nil
}

// MenuBar returns a copy of the menus [Window.SetMenuBar] gave the window.
// Call it on the UI goroutine.
func (w *Window) MenuBar() []menu.Menu { return cloneMenus(w.menu.menus) }

// MenuBarShown reports whether the system is showing the window's menu bar
// outside the page. It is always true on Windows and macOS. On Linux why says
// what is missing while it is false: an error matching oneplatform.ErrNoMenuHost
// (no program draws global menus) or oneplatform.ErrNoMenuAddress (this window cannot
// tell the desktop where its menu is); why is nil while shown is true. A
// headless app on Linux has a global menu only while the harness says so. Call
// it on the UI goroutine.
func (w *Window) MenuBarShown() (shown bool, why error) {
	switch {
	case nativeShell():
		return true, nil
	case w.app.cfg.Headless:
		if w.app.menuHost {
			return true, nil
		}
		return false, oneplatform.ErrNoMenuHost
	case w.menu.served:
		return true, nil
	}
	if err := w.plat.ProbeMenuBar(); err != nil {
		return false, err
	}
	// A host is there, but no menus have been given to it.
	return false, nil
}

// OnMenuBarShownChanged registers fn to run on the UI goroutine when the answer
// of [Window.MenuBarShown] changes: a global menu appearing or going away. It
// reports changes once the window has been given menus. Call it on the UI
// goroutine.
// The returned function removes it.
func (w *Window) OnMenuBarShownChanged(fn func(shown bool)) (remove func()) {
	w.menu.shown = w.menuShownNow()
	return w.menu.listeners.Add(fn)
}

func (w *Window) menuShownNow() bool {
	switch {
	case nativeShell():
		return true
	case w.app.cfg.Headless:
		return w.app.menuHost
	}
	return w.menu.served
}

// attachMenuBar gives the window's menus to the global menu, if there is one.
// again drops what was served first, for a host that has changed.
func (w *Window) attachMenuBar(again bool) {
	if !nativeShell() && !w.app.cfg.Headless && runtime.GOOS == "linux" {
		if again || len(w.menu.menus) == 0 {
			w.closeMenuBar()
		}
		if len(w.menu.menus) > 0 {
			// Without a bus or a menu host it fails: MenuBarShown says why.
			if err := w.plat.SetMenuBar(barMenus(w.menu.menus)); err == nil {
				w.menu.served = true
			} else {
				w.closeMenuBar()
			}
		}
	}
	if now := w.menuShownNow(); now != w.menu.shown {
		w.menu.shown = now
		for fn := range w.menu.listeners.All() {
			fn(now)
		}
	}
}

func (w *Window) closeMenuBar() {
	if w.menu.served {
		_ = w.plat.SetMenuBar(nil)
		w.menu.served = false
	}
}

func (w *Window) choose(id string) {
	if !w.closed && id != "" && !w.answerMenuItem(id) && w.menu.onItem != nil {
		w.menu.onItem(id)
	}
}

// chooseMenuItem runs the enabled item at path, a menu's title then one label
// per level, compared without mnemonic markers.
func (w *Window) chooseMenuItem(path []string) bool {
	if len(path) < 2 {
		return false
	}
	i := slices.IndexFunc(w.menu.menus, func(m menu.Menu) bool { return menuText(m.Title) == path[0] })
	if i < 0 {
		return false
	}
	items := w.menu.menus[i].Items
	for n, label := range path[1:] {
		j := slices.IndexFunc(items, func(it menu.Item) bool {
			return it.Kind != menu.Separator && menuText(it.Label) == label
		})
		if j < 0 || items[j].Disabled {
			return false
		}
		if n == len(path)-2 {
			if len(items[j].Children) > 0 {
				return false
			}
			id := items[j].ID
			w.app.Post(func() { w.choose(id) })
			return true
		}
		items = items[j].Children
	}
	return false
}

// reattachMenuBars gives the menu bars to the global menu again after it
// appeared, went away or restarted.
func (a *App) reattachMenuBars() {
	for _, w := range slices.Clone(a.windows) {
		if !w.closed && (len(w.menu.menus) > 0 || w.menu.listeners.Len() > 0) {
			w.attachMenuBar(true)
		}
	}
}

func cloneMenus(menus []menu.Menu) []menu.Menu {
	out := slices.Clone(menus)
	for i := range out {
		out[i].Items = cloneItems(out[i].Items)
	}
	return out
}

func cloneItems(items []menu.Item) []menu.Item {
	var clone func([]menu.Item, int) []menu.Item
	clone = func(in []menu.Item, depth int) []menu.Item {
		out := slices.Clone(in)
		for i := range out {
			if depth < 16 {
				out[i].Children = clone(out[i].Children, depth+1)
			} else {
				out[i].Children = nil
			}
		}
		return out
	}
	return clone(items, 0)
}

// barMenus converts menus to what the global menu shows: without mnemonics.
func barMenus(menus []menu.Menu) []menu.Menu {
	plain := func(label string) string { return strings.ReplaceAll(menuText(label), "&", "&&") }
	var items func([]menu.Item) []menu.Item
	items = func(in []menu.Item) []menu.Item {
		var out []menu.Item
		for _, it := range in {
			if it.Kind == menu.Separator {
				out = append(out, menu.Item{Kind: menu.Separator})
				continue
			}
			it.Label, it.Shortcut, it.Children = plain(it.Label), strings.TrimSpace(it.Shortcut), items(it.Children)
			out = append(out, it)
		}
		return out
	}
	out := make([]menu.Menu, len(menus))
	for i, m := range menus {
		out[i] = menu.Menu{Title: plain(m.Title), Items: items(m.Items)}
	}
	return out
}
