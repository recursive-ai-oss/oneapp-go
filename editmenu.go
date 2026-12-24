package oneapp

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// WithContextMenu turns the edit menu on or off: the menu a right click, the
// Menu key, Shift+F10 or a long press opens over fields and selected text. The
// page receives its contextmenu events either way, and PreventDefault on one
// turns the menu off for that element. On by default.
func WithContextMenu(on bool) WindowOption {
	return windowOption(func(c *config) { c.NoContextMenu = !on })
}

// editMenu is the open edit menu.
type editMenu struct {
	// popup is the window of a menu the app draws, nil for the system's own.
	popup *Window
	kind  string // "context" or "selection"
	// picture marks the menu of an img.
	picture bool
	rows    []editRow
	// target is what the menu was opened over, which for page text is not
	// where the focus is.
	target textTarget
}

type editRow struct {
	label, shortcut string
	disabled        bool
	run             func()
}

func (w *Window) menuOpen() bool {
	m := w.text.menu
	return m != nil && (m.popup == nil || !m.popup.Closed())
}

func (w *Window) closeMenu() {
	if w.menuOpen() {
		if p := w.text.menu.popup; p != nil {
			p.destroy()
		} else {
			w.plat.DismissContextMenu()
		}
	}
	w.text.menu = nil
}

func (w *Window) showEditMenu(kind string, rows []editRow, x, y float64) {
	w.closeMenu()
	if len(rows) == 0 {
		return
	}
	items := make([]menu.Item, len(rows))
	for i, r := range rows {
		// Row labels are plain text: no mnemonic marker.
		items[i] = menu.Item{ID: strconv.Itoa(i), Label: strings.ReplaceAll(r.label, "&", "&&"), Disabled: r.disabled}
	}
	if w.app.systemMenus && w.showSystemMenu(kind, rows, items, x, y) {
		return
	}
	m, err := w.ShowMenu(items, changeset.Rect{X: x, Y: y}, func(id string) {
		i, err := strconv.Atoi(id)
		if err != nil {
			return
		}
		w.text.menu = nil
		rows[i].run()
		w.repaint()
	})
	if err != nil {
		w.errs = append(w.errs, err)
		return
	}
	w.text.menu = &editMenu{popup: m.win, kind: kind, rows: rows}
}

// showSystemMenu opens the system's own popup menu at x, y, and reports
// whether it did. Its answer is one [event.ContextMenuClosed].
func (w *Window) showSystemMenu(kind string, rows []editRow, items []menu.Item, x, y float64) bool {
	z := w.pageScale()
	if !w.plat.CanShowContextMenu() || w.plat.ShowContextMenu(items, float32(x*z), float32(y*z)) != nil {
		return false
	}
	w.text.menusOpened++
	w.text.menu = &editMenu{kind: kind, rows: rows}
	return true
}

// systemMenuClosed runs the row chosen from the system's menu. The answer of a
// menu another has replaced changes nothing.
func (w *Window) systemMenuClosed(id string) {
	if w.text.menusOpened > 0 {
		w.text.menusOpened--
	}
	m := w.text.menu
	if w.text.menusOpened > 0 || m == nil || m.popup != nil {
		return
	}
	w.text.menu = nil
	if i, err := strconv.Atoi(id); err == nil && i >= 0 && i < len(m.rows) && !m.rows[i].disabled {
		m.rows[i].run()
		w.repaint()
	}
}

// editRows are the commands for a target, greyed where they cannot apply.
func (w *Window) editRows(t textTarget) []editRow {
	p := w.doc.Page()
	copyRow := func(on bool) editRow {
		return editRow{"Copy", "Ctrl+C", !on, func() { p.Copy() }}
	}
	all := func(on bool) editRow { return editRow{"Select All", "Ctrl+A", !on, func() { p.SelectAll() }} }
	switch t.kind {
	case "text":
		return []editRow{copyRow(p.SelectedText() != ""), all(true)}
	case "none":
		return nil
	}
	sel := w.selectedText(t) != ""
	full := true
	if t.kind == "field" {
		st, _ := p.State(t.id)
		full = st.Value != ""
		sel = st.SelectionEnd > st.SelectionStart
	}
	secret := t.password()
	if t.readOnly() {
		return []editRow{copyRow(sel && !secret), all(full)}
	}
	clip, _ := w.app.plat.Clipboard().Text()
	return []editRow{
		{"Undo", "Ctrl+Z", !p.CanUndo(), func() { p.Undo() }},
		{"Redo", "Ctrl+Shift+Z", !p.CanRedo(), func() { p.Redo() }},
		{"Cut", "Ctrl+X", !sel || secret, func() { p.Cut() }},
		copyRow(sel && !secret),
		{"Paste", "Ctrl+V", clip == "", func() { p.Paste() }},
		{"Delete", "Delete", !sel, func() { w.pressKey(keys.KeyDelete) }},
		all(full),
	}
}

// pressKey sends one key to the page as the keyboard would.
func (w *Window) pressKey(k keys.Key) {
	w.handle(event.Key{Key: k, Down: true})
	w.handle(event.Key{Key: k})
}

// contextMenu opens the menu for a right click the page did not cancel.
func (w *Window) contextMenu(x, y float64) {
	if w.spec.NoContextMenu {
		return
	}
	p := w.doc.Page()
	t := w.targetOf(p.ElementFromPoint(x, y))
	switch t.kind {
	case "field", "editable":
		p.Focus(t.id, onerender.FocusOptions{})
		if t.kind == "field" {
			// A click inside the selection keeps it; elsewhere the caret goes there.
			if off, ok := p.TextControlOffset(t.id, x, y); ok {
				st, _ := p.State(t.id)
				if off < st.SelectionStart || off > st.SelectionEnd || st.SelectionStart == st.SelectionEnd {
					p.SetSelectionRange(t.id, off, off, false)
				}
			}
		}
	default:
		if w.pictureMenu(x, y) {
			return
		}
		if p.SelectedText() == "" {
			return
		}
		t.kind = "text"
	}
	var rows []editRow
	if t.kind != "text" {
		rows = w.spellingRows(t, x, y)
	}
	rows = append(rows, w.editRows(t)...)
	w.repaint()
	w.showEditMenu("context", rows, x, y)
	if w.text.menu != nil {
		w.text.menu.target = t
	}
}

// keyboardMenu is contextMenu from the Menu key or Shift+F10: it fires the
// event at the focused element and opens at the caret.
func (w *Window) keyboardMenu() {
	p := w.doc.Page()
	t := w.focusedTarget()
	if t.kind == "none" {
		return
	}
	ev := &onerender.Event{Type: "contextmenu", Bubbles: true, Cancelable: true}
	if err := w.doc.Guard(func() { p.DispatchEvent(t.id, ev) }); err != nil {
		w.errs = append(w.errs, err)
	}
	if ev.DefaultPrevented || w.spec.NoContextMenu {
		return
	}
	r, ok := p.CaretRect()
	if !ok {
		return
	}
	w.showEditMenu("context", w.editRows(t), r.X, r.Y+r.H)
}

// ---- touch: long press, handles ---------------------------------------------

const (
	longPressDelay = 500 * time.Millisecond
	// longPressHold is how long the harness rests a finger by default.
	longPressHold = longPressDelay + 80*time.Millisecond
	touchSlop     = 8.0
	handleReach   = 16.0
	handleSize    = 12.0
	// handleItem is the first display item id of the handles, far above the
	// ids the page gives its own.
	handleItem = onerender.ItemID(1 << 61)
)

type touchEdit struct {
	seq    int
	down   bool
	x, y   float64
	target textTarget
	drag   int // 0 none, 1 the start handle, 2 the end handle
}

func (w *Window) touchButton(x, y float64, down bool) bool {
	t := &w.text.touch
	if down {
		t.seq++
		t.down, t.x, t.y, t.drag = true, x, y, 0
		if w.text.handles {
			start, end, ok := w.handlePoints()
			near := func(h handlePoint) bool {
				return math.Abs(x-h.X) <= handleReach && y >= h.Y-h.H-handleReach && y <= h.Y+handleReach+handleSize
			}
			switch {
			case ok && near(end):
				t.drag = 2
				return true
			case ok && near(start):
				t.drag = 1
				return true
			}
			w.hideHandles()
		}
		seq := t.seq
		w.app.sched.Schedule(longPressDelay, func() {
			if t.down && t.seq == seq && !w.closed {
				w.longPressed(t.x, t.y)
			}
		})
		return false
	}
	t.down = false
	if t.drag != 0 {
		t.drag = 0
		w.selectionMenu()
		return true
	}
	if w.text.swallow {
		// The page is told the touch was taken over, so it makes no click.
		w.text.swallow = false
		w.doc.Touch(onerender.TouchCancel)
		return true
	}
	return false
}

func (w *Window) touchMove(x, y float64) bool {
	t := &w.text.touch
	if t.drag != 0 {
		w.dragHandle(t.drag, x, y)
		return true
	}
	if t.down && math.Hypot(x-t.x, y-t.y) > touchSlop {
		t.down = false
	}
	return w.text.swallow
}

// wordAt returns the UTF-16 bounds of the word of s at offset.
func wordAt(s string, offset int) (from, to int) {
	u := utf16.Encode([]rune(s))
	offset = max(0, min(offset, len(u)))
	word := func(i int) bool {
		r := rune(u[i])
		return utf16.IsSurrogate(r) || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '\'' || r == '_'
	}
	from, to = offset, offset
	for from > 0 && word(from-1) {
		from--
	}
	for to < len(u) && word(to) {
		to++
	}
	return from, to
}

// longPressed selects the word under a resting finger.
func (w *Window) longPressed(x, y float64) {
	p := w.doc.Page()
	under := p.ElementFromPoint(x, y)
	// The page hears contextmenu first and may keep the press to itself.
	ev := &onerender.Event{Type: "contextmenu", Bubbles: true, Cancelable: true, Composed: true, ClientX: x, ClientY: y}
	if err := w.doc.Guard(func() { p.DispatchEvent(under, ev) }); err != nil {
		w.errs = append(w.errs, err)
	}
	if ev.DefaultPrevented || w.spec.NoContextMenu {
		w.text.swallow = true
		return
	}
	t := w.targetOf(under)
	switch t.kind {
	case "field":
		p.Focus(t.id, onerender.FocusOptions{})
		off, ok := p.TextControlOffset(t.id, x, y)
		if !ok {
			return
		}
		st, _ := p.State(t.id)
		from, to := wordAt(st.Value, off)
		p.SetSelectionRange(t.id, from, to, false)
	default:
		c, ok := p.CaretFromPoint(x, y)
		if !ok || !c.InText {
			return
		}
		n := w.domNode(c.Text)
		if n == nil || n.IsElement() {
			return
		}
		from, to := wordAt(n.Text(), c.Offset)
		if from == to || !p.SetSelection(onerender.TextPosition{Node: c.Text, Offset: from}, onerender.TextPosition{Node: c.Text, Offset: to}) {
			return
		}
		if t.kind == "none" {
			t.kind = "text"
		}
	}
	w.text.touch.target = t
	w.text.swallow = true
	// An empty field has a caret and nothing to drag.
	if st, ok := p.State(t.id); t.kind != "field" || ok && st.SelectionStart != st.SelectionEnd {
		w.text.handles = true
	}
	w.repaint()
	w.selectionMenu()
}

func (w *Window) selectionMenu() {
	start, _, ok := w.handlePoints()
	if !ok {
		start = handlePoint{X: w.text.touch.x, Y: w.text.touch.y}
	}
	// A touch menu shows what applies: no greyed rows and no editing history.
	var rows []editRow
	for _, r := range w.editRows(w.text.touch.target) {
		if !r.disabled && r.label != "Undo" && r.label != "Redo" && r.label != "Delete" {
			rows = append(rows, r)
		}
	}
	w.showEditMenu("selection", rows, start.X, math.Max(start.Y-start.H-40, 0))
}

func (w *Window) hideHandles() {
	if w.text.handles {
		w.text.handles = false
		w.repaint()
	}
}

// handlePoint is the bottom of the line at one end of the selection, in CSS px.
type handlePoint struct{ X, Y, H float64 }

func (w *Window) handlePoints() (start, end handlePoint, ok bool) {
	p := w.doc.Page()
	t := w.text.touch.target
	if t.kind == "field" {
		st, is := p.State(t.id)
		if !is {
			return start, end, false
		}
		// The caret rectangle is the only geometry a control gives, so the
		// caret visits both ends and the selection is put back.
		sx, sy := p.ScrollOffset(p.ScrollingElement())
		at := func(off int) (handlePoint, bool) {
			p.SetSelectionRange(t.id, off, off, false)
			r, ok := p.CaretRect()
			return handlePoint{r.X - sx, r.Y + r.H - sy, r.H}, ok
		}
		a, ok1 := at(st.SelectionStart)
		b, ok2 := at(st.SelectionEnd)
		p.SetSelectionRange(t.id, st.SelectionStart, st.SelectionEnd, false)
		return a, b, ok1 && ok2
	}
	rs := p.SelectionRects()
	if len(rs) == 0 {
		return start, end, false
	}
	a, b := rs[0], rs[len(rs)-1]
	return handlePoint{a.X, a.Y + a.H, a.H}, handlePoint{b.X + b.W, b.Y + b.H, b.H}, true
}

func (w *Window) dragHandle(which int, x, y float64) {
	p := w.doc.Page()
	t := w.text.touch.target
	start, end, ok := w.handlePoints()
	if !ok {
		return
	}
	// The handle hangs below its line: aim at the middle of the line above the finger.
	h := end.H
	if which == 1 {
		h = start.H
	}
	y -= h / 2
	if t.kind == "field" {
		off, ok := p.TextControlOffset(t.id, x, y)
		if !ok {
			return
		}
		st, _ := p.State(t.id)
		from, to := st.SelectionStart, st.SelectionEnd
		if which == 1 && off < to {
			from = off
		} else if which == 2 && off > from {
			to = off
		}
		p.SetSelectionRange(t.id, from, to, false)
	} else {
		c, ok := p.CaretFromPoint(x, y)
		a, b, has := p.SelectionRange()
		if !ok || !c.InText || !has {
			return
		}
		pos := onerender.TextPosition{Node: c.Text, Offset: c.Offset}
		if which == 1 {
			p.SetSelection(pos, b)
		} else {
			p.SetSelection(a, pos)
		}
	}
	w.repaint()
}

func (w *Window) paintHandles(l *onerender.DisplayList) {
	start, end, ok := w.handlePoints()
	if !ok {
		return
	}
	// The browser default selection blue.
	blue := onerender.SolidPaint(onerender.Color{R: 0, G: 0.4, B: 0.85, A: 1})
	const r = handleSize / 2
	for i, h := range []handlePoint{start, end} {
		box := onerender.Rect{X: h.X - r, Y: h.Y, W: handleSize, H: handleSize}
		if err := l.FillRoundedRect(handleItem+onerender.ItemID(i), box, onerender.Radii{r, r, r, r, r, r, r, r}, blue); err != nil {
			w.errs = append(w.errs, err)
		}
	}
}
