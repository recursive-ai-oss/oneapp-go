package kit

import (
	"strings"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// typeaheadWindow is how long typed letters keep extending the prefix.
const typeaheadWindow = time.Second

// DropdownMenu is a menu button: the trigger goes in the "trigger" slot and
// the items ([DropdownMenuItem], [DropdownMenuCheckboxItem],
// [DropdownMenuRadioItem], [DropdownMenuLabel], [DropdownMenuSeparator]) in the
// default slot.
//
// Keyboard (WAI-ARIA Authoring Practices, menu button): Enter, Space and the
// Down Arrow on the trigger open the menu on its first item, the Up Arrow on
// its last, and a click on the menu itself. Inside, Up and Down move and wrap,
// Home and End jump, a letter jumps to the next item whose Text starts with
// it (typing on extends the prefix for a second), Enter and Space choose, and
// Escape and Tab close it. Closing returns focus to the trigger. Items take
// focus as the keys and the pointer move; a disabled item is skipped.
type DropdownMenu struct {
	oneui.Base
	// Model is the *Overlay that holds the open state; without one the
	// menu keeps its own.
	Model *Overlay `oneui:"param"`
	// Side is "bottom" (the default), "top", "left" or "right"; Align is
	// "start" (the default), "center" or "end".
	Side  Side  `oneui:"param"`
	Align Align `oneui:"param"`
	// SideOffset is the gap to the trigger in CSS px; 0 means 4.
	SideOffset int `oneui:"param"`
	// Label is the menu's accessible name; ID its element id.
	Label string `oneui:"param"`
	ID    string `oneui:"param"`

	// open mirrors the model.
	open bool

	// Set by the template, which binds the elements; do not set them.
	Anchor, Trigger, Layer oneui.ElementRef
	own                    *Overlay
	trig                   oneui.NodeID
	initial                int // item to focus on opening: 0 none, 1 first, -1 last
	entering               bool
	typed                  string
	typedAt                time.Time
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

func (m *DropdownMenu) offset() float64 {
	if m.SideOffset == 0 {
		return 4
	}
	return float64(m.SideOffset)
}

// OnMounted follows the model.
func (m *DropdownMenu) OnMounted() {
	o := modelOf(m.Model, &m.own)
	m.AtDispose(o.OnChange(m.sync))
	m.sync()
}

func (m *DropdownMenu) sync() {
	open := modelOf(m.Model, &m.own).IsOpen()
	if open == m.open {
		return
	}
	m.apply(open)
	if m.OnOpenChange != nil {
		m.OnOpenChange(open)
	}
}

func (m *DropdownMenu) apply(open bool) {
	if !open {
		m.entering = false
		returnFocus(m.Context(), &m.Layer, m.trig)
		setState(&m.Base, &m.open, false)
		return
	}
	m.Context().AfterCommit(m.opened)
	setState(&m.Base, &m.open, true)
	m.trig = 0
	if l, err := m.Trigger.Tabbable(); err == nil && len(l) > 0 {
		m.trig = l[0]
	}
	m.typed = ""
	// A host may apply the change set that built the menu only after the
	// current event returns; measure again on its next turn.
	_, _ = m.SetTimeout(0, m.place)
}

// opened places the menu, which shows it, then moves focus into it.
func (m *DropdownMenu) opened() {
	if !m.open {
		return
	}
	m.place()
	// Only a shown menu takes focus: after the commit that placed it.
	m.Context().AfterCommit(func() {
		if m.open && !m.focusInitial() {
			// Opened by a click, or the items cannot be asked for yet: the
			// menu takes the focus, and MenuFocus moves it on.
			m.entering = m.initial != 0
			_ = m.Layer.Focus()
		}
	})
}

func (m *DropdownMenu) place() {
	if m.open {
		placeLayer(m.Context(), &m.Anchor, &m.Layer, sideOf(m.Side, SideBottom), alignOf(m.Align, AlignStart), m.offset())
	}
}

// focusInitial focuses the item the key that opened the menu asks for.
func (m *DropdownMenu) focusInitial() bool {
	if m.initial == 0 {
		return false
	}
	items := m.items()
	if len(items) == 0 {
		return false
	}
	at := 0
	if m.initial < 0 {
		at = len(items) - 1
	}
	m.Context().Focus(items[at])
	m.initial, m.entering = 0, false
	return true
}

// menuFocus moves focus to the first or last item where only the menu itself
// could be focused when it opened.
func (m *DropdownMenu) menuFocus(e *oneui.Event) {
	if m.entering && e.Target == m.Layer.Node() {
		m.entering = false
		m.focusInitial()
	}
}

// items lists the choosable items in the menu in document order.
func (m *DropdownMenu) items() []oneui.NodeID {
	list, err := m.Layer.Tabbable()
	if err != nil {
		return nil
	}
	ctx := m.Context()
	out := list[:0:0]
	for _, n := range list {
		if e, ok := entryOf(ctx, n); ok && !e.entryDisabled() {
			out = append(out, n)
		}
	}
	return out
}

// triggerClick toggles the menu; a click opens it with nothing chosen.
func (m *DropdownMenu) triggerClick() {
	m.initial = 0
	modelOf(m.Model, &m.own).Toggle()
}

// triggerKey opens the menu from the keyboard.
func (m *DropdownMenu) triggerKey(e *oneui.Event) {
	switch e.Key {
	case "ArrowDown", "Down", "Enter", " ", "Spacebar":
		e.PreventDefault()
		if !m.open {
			m.initial = 1
			modelOf(m.Model, &m.own).Show()
		}
	case "ArrowUp", "Up":
		e.PreventDefault()
		if !m.open {
			m.initial = -1
			modelOf(m.Model, &m.own).Show()
		}
	case "Escape":
		if m.open {
			e.PreventDefault()
			m.closeToTrigger()
		}
	}
}

// dismiss closes the menu after a press outside it.
func (m *DropdownMenu) dismiss() { modelOf(m.Model, &m.own).Hide() }

func (m *DropdownMenu) closeToTrigger() {
	modelOf(m.Model, &m.own).Hide()
	if m.trig != 0 {
		restoreFocus(m.Context(), m.trig)
	}
}

// layerClick chooses the item under the pointer.
func (m *DropdownMenu) layerClick(e *oneui.Event) {
	if it, ok := entryAt(m.Context(), e.Target); ok {
		m.choose(it)
	}
}

func (m *DropdownMenu) choose(it menuEntry) {
	if it.entryDisabled() {
		return
	}
	if it.fire() {
		m.closeToTrigger()
	}
}

// layerKey handles the keys of an open menu.
func (m *DropdownMenu) layerKey(e *oneui.Event) {
	ctx := m.Context()
	switch e.Key {
	case "Escape":
		e.PreventDefault()
		m.closeToTrigger()
	case "Tab":
		e.PreventDefault()
		m.closeToTrigger()
	case "ArrowDown", "Down":
		e.PreventDefault()
		m.step(+1)
	case "ArrowUp", "Up":
		e.PreventDefault()
		m.step(-1)
	case "Home":
		e.PreventDefault()
		if l := m.items(); len(l) > 0 {
			ctx.Focus(l[0])
		}
	case "End":
		e.PreventDefault()
		if l := m.items(); len(l) > 0 {
			ctx.Focus(l[len(l)-1])
		}
	case "Enter", " ", "Spacebar":
		e.PreventDefault()
		if cur, _ := ctx.ActiveElement(); cur != 0 {
			if it, ok := entryOf(ctx, cur); ok {
				m.choose(it)
			}
		}
	default:
		if e.Modifiers&(changeset.ModControl|changeset.ModAlt|changeset.ModMeta) == 0 && utf8.RuneCountInString(e.Key) == 1 && e.Key != " " {
			e.PreventDefault()
			m.typeahead(e.Key)
		}
	}
}

// step moves focus to the next or previous item, wrapping at the ends.
func (m *DropdownMenu) step(d int) {
	l := m.items()
	if len(l) == 0 {
		return
	}
	cur, _ := m.Context().ActiveElement()
	at := -1
	for i, n := range l {
		if n == cur {
			at = i
		}
	}
	switch {
	case at < 0 && d > 0:
		at = 0
	case at < 0:
		at = len(l) - 1
	default:
		at = (at + d + len(l)) % len(l)
	}
	m.Context().Focus(l[at])
}

// typeahead jumps to the next item whose text starts with what was typed in
// the last second; a repeated single letter cycles through the items that
// start with it.
func (m *DropdownMenu) typeahead(k string) {
	now := time.Now()
	if now.Sub(m.typedAt) > typeaheadWindow {
		m.typed = ""
	}
	m.typedAt = now
	m.typed += strings.ToLower(k)
	l := m.items()
	if len(l) == 0 {
		return
	}
	ctx := m.Context()
	cur, _ := ctx.ActiveElement()
	start := 0
	for i, n := range l {
		if n == cur {
			start = i
		}
	}
	prefix := m.typed
	cycle := len(prefix) > 1 && strings.Trim(prefix, string(prefix[0])) == ""
	if cycle {
		prefix = prefix[:1]
	}
	from := start
	if len(m.typed) == 1 || cycle {
		from = start + 1 // look past the current item first
	}
	for i := 0; i < len(l); i++ {
		n := l[(from+i)%len(l)]
		if it, ok := entryOf(ctx, n); ok && strings.HasPrefix(strings.ToLower(it.entryText()), prefix) {
			ctx.Focus(n)
			return
		}
	}
}

func (m *DropdownMenu) isOpen() bool { return m.open }
