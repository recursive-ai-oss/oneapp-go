package oneapp

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf8"

	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneui/changeset"
)

// The menu item IDs a window answers itself, in [Window.ShowMenu] and in its
// menu bar: the app's function is not called for them.
const (
	// MenuItemUndo does what [Window.RunUndo](false) does.
	MenuItemUndo = "oneapp.undo"
	// MenuItemRedo does what [Window.RunUndo](true) does.
	MenuItemRedo = "oneapp.redo"
)

// PopupMenu is an open popup menu; see [Window.ShowMenu].
type PopupMenu struct {
	win *Window
}

// Open reports whether the menu is still showing.
func (m *PopupMenu) Open() bool { return !m.win.closed }

// Window returns the popup window that holds the menu.
func (m *PopupMenu) Window() *Window { return m.win }

// Close removes the menu and its submenus without a pick. It does nothing once
// the menu is gone.
func (m *PopupMenu) Close() { m.win.destroy() }

// ShowMenu opens a popup menu under the anchor rectangle (CSS pixels in this
// window's content) and takes the keyboard: Arrow keys and Home and End move
// over the items that can be chosen, Enter or Space picks, Right opens a
// submenu and Left leaves it, Escape closes. A click outside dismisses it.
//
// The items are those of a menu bar and a tray menu (package menu). pick, which
// may be nil, receives the chosen item's ID on the UI goroutine, after the menu
// has closed. A check mark does not change by itself: keep the state and pass
// it the next time.
func (w *Window) ShowMenu(items []menu.Item, anchor changeset.Rect, pick func(id string)) (*PopupMenu, error) {
	return w.openMenu(cloneItems(items), anchor, 0, false, func(id string) {
		if !w.answerMenuItem(id) && pick != nil {
			pick(id)
		}
	})
}

// answerMenuItem runs the items the window answers itself.
func (w *Window) answerMenuItem(id string) bool {
	if id != MenuItemUndo && id != MenuItemRedo {
		return false
	}
	if _, err := w.RunUndo(id == MenuItemRedo); err != nil {
		w.fail(err)
	}
	return true
}

const (
	menuRowHeight  = 32
	menuRuleHeight = 9
	menuPad        = 4
	menuMinWidth   = 180
	// maxMenuDepth is how deep submenus go, as package menu says.
	maxMenuDepth = 8
)

const menuStyle = `body{margin:0;background:#fff;font:14px "Liberation Sans",sans-serif;color:#09090b}` +
	`#menu{box-sizing:border-box;padding:4px;border:1px solid #e4e4e7;border-radius:6px;outline:none;height:100%}` +
	`.mi{display:flex;align-items:center;height:32px;box-sizing:border-box;padding:0 8px;border-radius:4px;white-space:nowrap}` +
	`.mi.active{background:#f4f4f5}.mi.disabled{opacity:.5}` +
	`.dot{width:6px;height:6px;margin-right:8px;border-radius:3px}.checked .dot{background:#09090b}` +
	`.end{margin-left:auto;padding-left:16px;color:#71717a;font-size:12px}` +
	`.rule{height:1px;margin:4px -4px;background:#e4e4e7}`

// menuPage writes the items as a page and measures it. top holds where each
// item's row starts, for placing submenus.
func menuPage(items []menu.Item) (page string, width, height int, top []int) {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><style>` + menuStyle + `</style></head><body><div id="menu" role="menu" tabindex="0">`)
	width, height, top = menuMinWidth, menuPad+1, make([]int, len(items))
	for i, it := range items {
		top[i] = height
		switch {
		case it.Hidden:
			continue
		case it.Kind == menu.Separator:
			b.WriteString(`<div class="rule" role="separator"></div>`)
			height += menuRuleHeight
			continue
		}
		cls, role, attrs, end := "mi", "menuitem", "", ""
		switch it.Kind {
		case menu.Check, menu.Radio:
			role = "menuitemcheckbox"
			if it.Kind == menu.Radio {
				role = "menuitemradio"
			}
			attrs = ` aria-checked="false"`
			if it.Checked {
				cls, attrs = cls+" checked", ` aria-checked="true"`
			}
		}
		if it.Disabled {
			cls, attrs = cls+" disabled", attrs+` aria-disabled="true"`
		}
		label, shortcut := menuText(it.Label), shownShortcut(it.Shortcut)
		switch {
		case len(it.Children) > 0:
			attrs += ` aria-haspopup="menu"`
			end = `<span class="end">&#8250;</span>`
		case shortcut != "":
			end = `<span class="end">` + escapeHTML(shortcut) + `</span>`
		}
		// An estimate is enough: a long label widens the menu.
		width = max(width, 64+8*(utf8.RuneCountInString(label)+utf8.RuneCountInString(shortcut)))
		fmt.Fprintf(&b, `<div id="mi%d" class="%s" role="%s"%s><span class="dot"></span>%s%s</div>`, i, cls, role, attrs, escapeHTML(label), end)
		height += menuRowHeight
	}
	b.WriteString(`</div></body></html>`)
	return b.String(), min(width, 480), height + menuPad + 1, top
}

// shownShortcut is an item's key combination as a menu shows it, empty for text
// that cannot be read.
func shownShortcut(s string) string {
	a, err := menu.ParseAccelerator(s)
	if err != nil {
		return ""
	}
	text := a.String()
	if runtime.GOOS == "darwin" {
		text = strings.Replace(strings.Replace(text, "Ctrl+", "Cmd+", 1), "MacCmd+", "Ctrl+", 1)
	}
	return text
}

// openMenu opens one level. byKey is a submenu opened from the keyboard, which
// starts on its first item.
func (w *Window) openMenu(items []menu.Item, anchor changeset.Rect, depth int, byKey bool, chosen func(id string)) (*PopupMenu, error) {
	page, width, height, top := menuPage(items)
	can := func(i int) bool {
		return i >= 0 && i < len(items) && !items[i].Hidden && !items[i].Disabled && items[i].Kind != menu.Separator
	}
	active, subAt := -1, -1
	var this, sub *PopupMenu
	openSub := func(i int, byKey bool) {
		if this == nil || this.win.closed || sub != nil && sub.Open() && subAt == i {
			return
		}
		if sub != nil {
			sub.Close()
			sub = nil
		}
		if i < 0 || depth >= maxMenuDepth {
			return
		}
		// The submenu's first row lines up with the row that opens it.
		at := changeset.Rect{X: float64(width - menuPad), Y: float64(top[i] - menuPad - 2), W: 1}
		m, err := this.win.openMenu(items[i].Children, at, depth+1, byKey, func(id string) {
			this.Close()
			chosen(id)
		})
		if err != nil {
			w.fail(err)
			return
		}
		sub, subAt = m, i
	}
	choose := func(i int, byKey bool) {
		if !can(i) {
			return
		}
		w.app.Post(func() {
			switch {
			case len(items[i].Children) > 0:
				openSub(i, byKey)
			case this != nil && this.Open():
				this.Close()
				chosen(items[i].ID)
			}
		})
	}
	leave := func() {
		w.app.Post(func() {
			if this != nil {
				this.Close()
			}
		})
	}
	setup := func(p Page) {
		rows := make([]changeset.NodeID, len(items))
		for i := range items {
			rows[i], _ = p.Find(fmt.Sprintf("#mi%d", i))
		}
		move := func(to int) {
			if active >= 0 {
				p.SetClass(rows[active], "active", false)
			}
			active = to
			if to >= 0 {
				p.SetClass(rows[to], "active", true)
			}
		}
		step := func(d int) {
			i := active
			for range items {
				i = (i + d + len(items)) % len(items)
				if can(i) {
					move(i)
					return
				}
			}
		}
		for i := range items {
			if rows[i] == 0 {
				continue
			}
			p.On(rows[i], "click", func(*changeset.Event) { choose(i, false) })
			p.On(rows[i], "mouseover", func(*changeset.Event) {
				if !can(i) || active == i {
					return
				}
				move(i)
				next := -1
				if len(items[i].Children) > 0 {
					next = i
				}
				w.app.Post(func() { openSub(next, false) })
			})
		}
		root, ok := p.Find("#menu")
		if !ok {
			return
		}
		p.On(root, "keydown", func(e *changeset.Event) {
			switch e.Key {
			case "ArrowDown":
				step(1)
			case "ArrowUp":
				step(-1)
			case "Home":
				active = -1
				step(1)
			case "End":
				active = 0
				step(-1)
			case "Enter", " ":
				choose(active, true)
			case "ArrowRight":
				if can(active) && len(items[active].Children) > 0 {
					choose(active, true)
				}
			case "ArrowLeft":
				if depth > 0 {
					leave()
				}
			case "Escape":
				leave()
			default:
				return
			}
			e.PreventDefault()
		})
		if byKey {
			step(1)
		}
		p.Focus(root)
	}
	pw, err := w.app.NewWindow(WithSize(width, height), WithHTML(page), WithSetup(setup),
		WithPopup(w, PopupOptions{Anchor: changeset.Rect{X: anchor.X, Y: anchor.Y + anchor.H, W: anchor.W, H: 1}, Grab: true}))
	if err != nil {
		return nil, err
	}
	this = &PopupMenu{win: pw}
	return this, nil
}

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
