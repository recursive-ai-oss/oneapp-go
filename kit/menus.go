package kit

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// menuKey handles the keys every open menu shares: Up, Down, Home and End
// move over the enabled items. It reports whether it took the key.
func menuKey(list *choices, at *choiceRow, key string) bool {
	var to *choiceRow
	switch key {
	case "ArrowDown":
		to = list.step(at, 1)
	case "ArrowUp":
		to = list.step(at, -1)
	case "Home":
		to = list.first()
	case "End":
		to = list.last()
	default:
		return false
	}
	if to != nil {
		_ = to.Ref.Focus()
	}
	return true
}

// ContextMenu is a menu opened on the area in its default slot by a right
// press, the Menu key or Shift+F10. It opens at the pointer (at the area for
// the keys) on its first item; Escape closes it.
type ContextMenu struct {
	oneui.Base
	// Label is the menu's accessible name.
	Label string `oneui:"param"`
	// Items are the menu's entries.
	Items []ActionItem `oneui:"param"`
	// OnSelect hears the chosen item's value.
	OnSelect func(string) `oneui:"param"`

	// open is whether the menu shows.
	// Model opens the menu from code.
	Model *ContextMenuModel `oneui:"param"`
	// Width is a CSS width; empty means as wide as the items.
	Width string `oneui:"param"`
	// OnOpenChange receives whether the menu is shown.
	OnOpenChange func(bool) `oneui:"param"`

	open bool

	// Set by the template, which binds the elements; do not set them.
	Area, Layer oneui.ElementRef
	list        choices
	x, y        float64
	prev        oneui.NodeID
}

// rows are the entries as shown.
func (m *ContextMenu) rows() []*choiceRow { return m.list.sync(m.Items) }

// left and Top place the menu.
func (m *ContextMenu) left() string { return px(m.x) }
func (m *ContextMenu) top() string  { return px(m.y) }

func (m *ContextMenu) openAt(x, y float64) {
	if m.open || m.Model != nil && m.Model.Native != nil && m.Model.Native(x, y) {
		return
	}
	m.x, m.y = x, y
	m.prev, _ = m.Context().ActiveElement()
	// Focus moves in the commit that shows the menu, not on a timer: a key
	// pressed right after opening must reach the first item.
	m.Context().AfterCommit(func() {
		if r := m.list.first(); r != nil && m.open {
			_ = r.Ref.Focus()
		}
	})
	setState(&m.Base, &m.open, true)
	if m.OnOpenChange != nil {
		m.OnOpenChange(true)
	}
}

func (m *ContextMenu) press(e *oneui.Event) {
	e.PreventDefault()
	m.openAt(e.ClientX, e.ClientY)
}

func (m *ContextMenu) areaKey(e *oneui.Event) {
	if e.Key != "ContextMenu" && !(e.Key == "F10" && e.Modifiers&changeset.ModShift != 0) {
		return
	}
	e.PreventDefault()
	x, y := 0.0, 0.0
	if r, ok, err := m.Area.Rect(); err == nil && ok {
		x, y = r.X, r.Y+r.H
	}
	m.openAt(x, y)
}

func (m *ContextMenu) close() {
	if !m.open {
		return
	}
	setState(&m.Base, &m.open, false)
	restoreFocus(m.Context(), m.prev)
	if m.OnOpenChange != nil {
		m.OnOpenChange(false)
	}
}

func (m *ContextMenu) choose(r *choiceRow) {
	if r.Disabled {
		return
	}
	m.close()
	if m.OnSelect != nil {
		m.OnSelect(r.Value)
	}
}

func (m *ContextMenu) key(r *choiceRow, e *oneui.Event) {
	switch {
	case e.Key == "Escape" || e.Key == "Tab":
		m.close()
	case e.Key == "Enter" || e.Key == " ":
		m.choose(r)
	case !menuKey(&m.list, r, e.Key):
		return
	}
	e.PreventDefault()
}

// Menubar is a row of menu titles. Down, Enter and Space open a menu on its
// first item; Left and Right move between titles and, while a menu is open,
// switch menus (WAI-ARIA Authoring Practices, menubar).
type Menubar struct {
	oneui.Base
	// Label is the bar's accessible name.
	Label string `oneui:"param"`
	// Menus are the titles and their entries, in order.
	Menus []MenubarMenu `oneui:"param"`
	// OnSelect hears the chosen item's value.
	OnSelect func(string) `oneui:"param"`

	bar  []*menubarRow
	open int // the open menu's index plus one; 0 is none
	cur  int // the trigger in the Tab order
}

// MenubarMenu is one menu of a Menubar.
type MenubarMenu struct {
	// ID is the id of the menu's element.
	ID string
	// Title is the text on the bar.
	Title string
	// Items are the menu's entries.
	Items []ActionItem
	// Disabled menus cannot be opened and are skipped by the arrow keys.
	Disabled bool
	// Width is the open menu's CSS width; empty means as wide as its items.
	Width string
}

type menubarRow struct {
	ID, Title string
	Items     []ActionItem
	Disabled  bool
	Width     string
	Cur       bool

	Ref   oneui.ElementRef
	Open  bool
	Index int
	list  choices
}

// Expanded is the title's aria-expanded value.
func (r *menubarRow) Expanded() string { return boolString(r.Open) }

// TabIndex keeps one title in the tab order.
func (r *menubarRow) TabIndex() string {
	if r.Cur {
		return "0"
	}
	return "-1"
}

// Entries are the menu's rows.
func (r *menubarRow) Entries() []*choiceRow { return r.list.sync(r.Items) }

// titles are the menus as shown.
func (m *Menubar) titles() []*menubarRow {
	for len(m.bar) < len(m.Menus) {
		m.bar = append(m.bar, &menubarRow{})
	}
	m.bar = m.bar[:len(m.Menus)]
	for i, r := range m.bar {
		r.ID, r.Title, r.Items = m.Menus[i].ID, m.Menus[i].Title, m.Menus[i].Items
		r.Disabled, r.Width = m.Menus[i].Disabled, m.Menus[i].Width
		r.Cur = i == m.cur
		r.Index, r.Open = i, m.open == i+1
	}
	return m.bar
}

func (m *Menubar) show(i int) {
	m.open = i + 1
	if i >= 0 {
		m.cur = i
	}
	if i >= 0 {
		m.Context().AfterCommit(func() {
			if m.open == i+1 && i < len(m.bar) {
				if r := m.bar[i].list.first(); r != nil {
					_ = r.Ref.Focus()
				}
			}
		})
	}
	m.InvalidateAll()
}

func (m *Menubar) close(i int) {
	m.show(-1)
	if i >= 0 && i < len(m.bar) {
		_ = m.bar[i].Ref.Focus()
	}
}

func (m *Menubar) click(r *menubarRow) {
	if r.Open {
		m.close(r.Index)
		return
	}
	m.show(r.Index)
}

func (m *Menubar) titleKey(r *menubarRow, e *oneui.Event) {
	switch e.Key {
	case "ArrowDown", "Enter", " ":
		m.show(r.Index)
	case "ArrowUp":
		m.show(r.Index)
		m.Context().AfterCommit(func() {
			if x := r.list.last(); x != nil && r.Open {
				_ = x.Ref.Focus()
			}
		})
	case "ArrowLeft":
		m.focus(m.next(r.Index, -1))
	case "ArrowRight":
		m.focus(m.next(r.Index, 1))
	default:
		return
	}
	e.PreventDefault()
}

func (m *Menubar) choose(r *menubarRow, c *choiceRow) {
	if c.Disabled {
		return
	}
	m.close(r.Index)
	if m.OnSelect != nil {
		m.OnSelect(c.Value)
	}
}

func (m *Menubar) itemKey(r *menubarRow, c *choiceRow, e *oneui.Event) {
	switch e.Key {
	case "Escape", "Tab":
		m.close(r.Index)
	case "Enter", " ":
		m.choose(r, c)
	case "ArrowLeft":
		m.show(m.next(r.Index, -1))
	case "ArrowRight":
		m.show(m.next(r.Index, 1))
	default:
		if !menuKey(&r.list, c, e.Key) {
			return
		}
	}
	e.PreventDefault()
}

// next is the enabled menu after i in direction d, wrapping.
func (m *Menubar) next(i, d int) int {
	n := len(m.bar)
	for range m.bar {
		i = (i + d + n) % n
		if !m.bar[i].Disabled {
			break
		}
	}
	return i
}

func (m *Menubar) focus(i int) {
	m.cur = i
	m.InvalidateAll()
	_ = m.bar[i].Ref.Focus()
}

// hover switches the open menu to the one under the pointer.
func (m *Menubar) hover(r *menubarRow) {
	if m.open != 0 && !r.Open && !r.Disabled {
		m.show(r.Index)
	}
}

// ContextMenuModel opens a ContextMenu from code. The app creates it, passes
// it as the menu's Model and calls OpenAt. It is used on the UI thread.
type ContextMenuModel struct {
	// Native is called with the position before the menu opens; return true
	// after showing the system's own menu, and the kit's stays closed.
	Native func(x, y float64) bool

	open func(x, y float64)
}

// NewContextMenuModel returns a model for one ContextMenu.
func NewContextMenuModel() *ContextMenuModel { return &ContextMenuModel{} }

// OpenAt opens the menu at a point of the viewport, in CSS pixels. It does
// nothing before the menu is mounted.
func (m *ContextMenuModel) OpenAt(x, y float64) {
	if m.open != nil {
		m.open(x, y)
	}
}

// OnMounted connects the menu to its Model.
func (m *ContextMenu) OnMounted() {
	if m.Model != nil {
		m.Model.open = m.openAt
		m.AtDispose(func() { m.Model.open = nil })
	}
}

func (c *ContextMenu) isOpen() bool { return c.open }
