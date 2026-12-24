package kit

import (
	"strconv"
	"sync/atomic"

	"recursiveai.org/go/oneui"
)

type nodeRef = oneui.NodeID

var optionSeq atomic.Int64

// SelectItem is one option of a [SelectBox]. Value is what the model holds
// when it is chosen; Text is what the list and the trigger show.
type SelectItem struct {
	oneui.Base
	// Model is the *SelectModel of the select this option belongs to.
	Model *SelectModel `oneui:"param"`
	// Value identifies the option.
	Value string `oneui:"param"`
	// Text is the label.
	Text string `oneui:"param"`
	// Disabled dims the option and keeps it from being chosen.
	Disabled bool `oneui:"param"`

	// active is true while the option is highlighted, Selected while it is
	// the value.
	active   bool
	selected bool

	// Set by the template, which binds the element; do not set it.
	Self oneui.ElementRef
	opt  *selectOption
	id   string
}

// optionID is the element id the trigger's aria-activedescendant names.
func (s *SelectItem) optionID() string {
	if s.id == "" {
		s.id = "option-" + strconv.FormatInt(optionSeq.Add(1), 10)
	}
	return s.id
}

// selectedAttr is the aria-selected attribute, "true" or "false".
func (s *SelectItem) selectedAttr() string { return boolStr(s.selected) }

// disabledAttr is the aria-disabled attribute: "true" or empty.
func (s *SelectItem) disabledAttr() string { return disabledAttr(s.Disabled) }

// OnMounted adds the option to its model and follows it.
func (s *SelectItem) OnMounted() {
	m := s.Model
	if m == nil {
		return
	}
	s.opt = &selectOption{value: s.Value, text: s.Text, disabled: s.Disabled, node: s.Self.Node(), id: s.optionID()}
	m.addOption(s.opt)
	cancel := m.Overlay.OnChange(s.sync)
	s.AtDispose(func() { cancel(); m.removeOption(s.opt) })
	s.sync()
}

func (s *SelectItem) sync() {
	m := s.Model
	idx := -1
	for i, o := range m.options {
		if o == s.opt {
			idx = i
		}
	}
	v, has := m.Value()
	setState(&s.Base, &s.active, m.IsOpen() && idx >= 0 && idx == m.active)
	setState(&s.Base, &s.selected, has && v == s.Value)
}

// SelectGroup groups options under a [SelectLabel] (role "group").
type SelectGroup struct{ oneui.Base }

// SelectLabel is a heading for a group of options.
type SelectLabel struct{ oneui.Base }

// SelectSeparator is a thin rule between options.
type SelectSeparator struct{ oneui.Base }

func (s *SelectItem) isActive() bool { return s.active }

func (s *SelectItem) isSelected() bool { return s.selected }
