package kit

import (
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

var listSeq atomic.Int64

// SelectBox is a select-only combobox: a button that shows the chosen text and
// opens a list of [SelectItem] options (its default slot). Its state is a
// [SelectModel].
//
// Keyboard (WAI-ARIA Authoring Practices, select-only combobox): the trigger
// keeps focus; the arrow keys, Enter and Space open the list on the chosen
// option (else the first); Up, Down, Home and End move the highlight, which
// stops at the ends; letters jump; Enter and Space choose; Tab chooses and
// moves on; Escape closes without choosing. Typing a letter on the closed
// trigger chooses the matching option. The list is built with the page and
// hidden while closed, so the trigger can show the chosen text.
//
// The list opens below the trigger, as wide as it at least, and flips above
// when it fits better there.
type SelectBox struct {
	oneui.Base
	// Model is the *SelectModel; give every SelectItem the same one.
	Model *SelectModel `oneui:"param"`
	// Placeholder is shown while nothing is chosen.
	Placeholder string `oneui:"param"`
	// TriggerID is the element id of the trigger button; Label its
	// accessible name.
	TriggerID string `oneui:"param"`
	Label     string `oneui:"param"`
	// TriggerText, when set, is what the trigger shows in place of the chosen option's text (for
	// example "Auto, using Built-in microphone"). The choice itself is unchanged and the list
	// still marks the chosen option.
	TriggerText string `oneui:"param"`
	// Width is the control's CSS width; the default is as wide as its text.
	Width string `oneui:"param"`
	// Disabled blocks the control.
	Disabled bool `oneui:"param"`
	// Invalid draws the destructive border and sets aria-invalid.
	Invalid bool `oneui:"param"`

	// Open, Shown, Expanded, ActiveID and NoValue mirror the model for the
	// bindings.
	open     bool
	chosen   string
	expanded string
	activeID string
	noValue  bool
	listID   string

	// Set by the template, which binds the elements; do not set them.
	Anchor, Trigger, Layer oneui.ElementRef
	own                    *SelectModel
	typed                  string
	typedAt                time.Time
}

func (s *SelectBox) model() *SelectModel {
	if s.Model != nil {
		return s.Model
	}
	if s.own == nil {
		s.own = NewSelectModel()
	}
	return s.own
}

// shownText is the text on the trigger: TriggerText, else the chosen option's text or the
// placeholder.
func (s *SelectBox) shownText() string {
	if s.TriggerText != "" {
		return s.TriggerText
	}
	return s.chosen
}

// empty reports whether the trigger shows the placeholder.
func (s *SelectBox) empty() bool { return s.TriggerText == "" && s.noValue }

// invalidAttr is the aria-invalid attribute: "true" or empty.
func (s *SelectBox) invalidAttr() string {
	return disabledAttr(s.Invalid || fieldInvalid(&s.Base, s.TriggerID))
}

// OnMounted follows the model.
func (s *SelectBox) OnMounted() {
	followField(&s.Base, s.TriggerID)
	m := s.model()
	setState(&s.Base, &s.listID, "list-"+strconv.FormatInt(listSeq.Add(1), 10))
	s.AtDispose(m.Overlay.OnChange(s.sync))
	s.sync()
}

func (s *SelectBox) sync() {
	m := s.model()
	was := s.open
	open := m.IsOpen()
	setState(&s.Base, &s.open, open)
	setState(&s.Base, &s.expanded, boolStr(open))
	if t := m.Text(); t != "" {
		setState(&s.Base, &s.chosen, t)
		setState(&s.Base, &s.noValue, false)
	} else {
		setState(&s.Base, &s.chosen, s.Placeholder)
		setState(&s.Base, &s.noValue, true)
	}
	id := ""
	if open && m.active >= 0 && m.active < len(m.options) {
		id = m.options[m.active].id
	}
	setState(&s.Base, &s.activeID, id)
	if open && !was {
		m.activate()
		_, _ = s.SetTimeout(0, s.shown)
	}
}

func (s *SelectBox) shown() {
	if !s.open {
		return
	}
	ctx := s.Context()
	if n := s.Layer.Node(); n != 0 {
		if a, ok, err := s.Anchor.Rect(); err == nil && ok {
			ctx.SetStyle(n, "min-width", px(a.W))
		}
	}
	placeLayer(ctx, &s.Anchor, &s.Layer, SideBottom, AlignStart, 4, true)
}

// triggerClick toggles the list.
func (s *SelectBox) triggerClick() {
	if s.Disabled {
		return
	}
	s.model().Toggle()
}

// dismiss closes the list after a press outside it.
func (s *SelectBox) dismiss() { s.model().Hide() }

// layerClick chooses the option under the pointer.
func (s *SelectBox) layerClick(e *oneui.Event) {
	m := s.model()
	ctx := s.Context()
	for i, o := range m.options {
		if o.node == 0 {
			continue
		}
		in := o.node == e.Target
		if !in {
			in, _ = ctx.Contains(o.node, e.Target)
		}
		if in {
			if o.disabled {
				return
			}
			m.active = i
			m.chooseActive()
			m.Hide()
			_ = s.Trigger.Focus()
			return
		}
	}
}

// triggerKey is the combobox keyboard.
func (s *SelectBox) triggerKey(e *oneui.Event) {
	if s.Disabled {
		return
	}
	m := s.model()
	if !m.IsOpen() {
		switch e.Key {
		case "ArrowDown", "Down", "ArrowUp", "Up", "Enter", " ", "Spacebar":
			e.PreventDefault()
			m.Show()
		default:
			if printable(e) {
				e.PreventDefault()
				s.typeClosed(e.Key)
			}
		}
		return
	}
	switch e.Key {
	case "ArrowDown", "Down":
		e.PreventDefault()
		m.move(+1)
	case "ArrowUp", "Up":
		e.PreventDefault()
		m.move(-1)
	case "Home":
		e.PreventDefault()
		m.edge(false)
	case "End":
		e.PreventDefault()
		m.edge(true)
	case "Enter", " ", "Spacebar":
		e.PreventDefault()
		m.chooseActive()
		m.Hide()
	case "Tab":
		// Choose and let Tab move focus on.
		m.chooseActive()
		m.Hide()
	case "Escape":
		e.PreventDefault()
		m.Hide()
	default:
		if printable(e) {
			e.PreventDefault()
			s.typeOpen(e.Key)
		}
	}
}

func printable(e *oneui.Event) bool {
	return e.Modifiers&(changeset.ModControl|changeset.ModAlt|changeset.ModMeta) == 0 && utf8.RuneCountInString(e.Key) == 1 && e.Key != " "
}

func (s *SelectBox) prefix(k string) string {
	now := time.Now()
	if now.Sub(s.typedAt) > typeaheadWindow {
		s.typed = ""
	}
	s.typedAt = now
	s.typed += strings.ToLower(k)
	return s.typed
}

// typeClosed chooses the first matching option while the list is closed.
func (s *SelectBox) typeClosed(k string) {
	m := s.model()
	p := s.prefix(k)
	if m.jump(p, 0) {
		m.chooseActive()
	}
}

// typeOpen moves the highlight to the next matching option.
func (s *SelectBox) typeOpen(k string) {
	m := s.model()
	p := s.prefix(k)
	from := m.active + 1
	if len(p) > 1 {
		from = m.active
	}
	m.jump(p, max(from, 0))
}

func (s *SelectBox) isOpen() bool { return s.open }

func (s *SelectBox) expandedAttr() string { return s.expanded }

func (s *SelectBox) currentID() string { return s.activeID }

func (s *SelectBox) listboxID() string { return s.listID }
