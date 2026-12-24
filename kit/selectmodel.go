package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"strings"
)

// selectOption is one option of a select as the model knows it.
type selectOption struct {
	value, text, id string
	disabled        bool
	// node is the option's element, for pointer hits.
	node nodeRef
}

// SelectModel is the state of a [SelectBox]: the chosen value, whether the
// list is open and which option is highlighted. The app creates one, passes it
// as the SelectBox's and every SelectItem's Model, and may read or change the
// value from code.
//
// A SelectModel is used from the goroutine that owns the oneui context the
// select is mounted in.
type SelectModel struct {
	Overlay

	value   string
	hasVal  bool
	options []*selectOption
	active  int // index of the highlighted option, -1 for none

	onChange listen.List[func(value string)]
}

// NewSelectModel returns a closed model with no value.
func NewSelectModel() *SelectModel { return &SelectModel{active: -1} }

// Value returns the chosen value and whether there is one.
func (m *SelectModel) Value() (string, bool) { return m.value, m.hasVal }

// SetValue chooses an option by value. An empty ok=false clears the choice
// with [SelectModel.Clear]. OnChange runs when the value changed.
func (m *SelectModel) SetValue(v string) {
	if m.hasVal && m.value == v {
		return
	}
	m.value, m.hasVal = v, true
	m.poke()
	for f := range m.onChange.All() {
		f(v)
	}
}

// Clear removes the choice.
func (m *SelectModel) Clear() {
	if !m.hasVal {
		return
	}
	m.value, m.hasVal = "", false
	m.poke()
}

// Text returns the label of the chosen option, or "" when there is none (or
// its option is not mounted).
func (m *SelectModel) Text() string {
	if !m.hasVal {
		return ""
	}
	for _, o := range m.options {
		if o.value == m.value {
			return o.text
		}
	}
	return ""
}

func (m *SelectModel) addOption(o *selectOption) {
	m.options = append(m.options, o)
	m.poke()
}

func (m *SelectModel) removeOption(o *selectOption) {
	for i, x := range m.options {
		if x == o {
			m.options = append(m.options[:i:i], m.options[i+1:]...)
			if m.active >= len(m.options) {
				m.active = len(m.options) - 1
			}
			break
		}
	}
	m.poke()
}

// enabled lists the indexes of the options that can be chosen.
func (m *SelectModel) enabled() []int {
	var l []int
	for i, o := range m.options {
		if !o.disabled {
			l = append(l, i)
		}
	}
	return l
}

// activate highlights the chosen option, else the first enabled one.
func (m *SelectModel) activate() {
	m.active = -1
	for i, o := range m.options {
		if m.hasVal && o.value == m.value && !o.disabled {
			m.active = i
		}
	}
	if m.active < 0 {
		if l := m.enabled(); len(l) > 0 {
			m.active = l[0]
		}
	}
	m.poke()
}

// move highlights the next (d > 0) or previous enabled option; at either end
// it stays.
func (m *SelectModel) move(d int) {
	l := m.enabled()
	if len(l) == 0 {
		return
	}
	at := -1
	for i, x := range l {
		if x == m.active {
			at = i
		}
	}
	switch {
	case at < 0 && d > 0:
		at = 0
	case at < 0:
		at = len(l) - 1
	default:
		at += d
		if at < 0 {
			at = 0
		}
		if at >= len(l) {
			at = len(l) - 1
		}
	}
	m.active = l[at]
	m.poke()
}

func (m *SelectModel) edge(last bool) {
	l := m.enabled()
	if len(l) == 0 {
		return
	}
	if last {
		m.active = l[len(l)-1]
	} else {
		m.active = l[0]
	}
	m.poke()
}

// jump highlights the next enabled option whose text starts with prefix,
// searching from the one after the highlighted one. It reports whether one
// matched.
func (m *SelectModel) jump(prefix string, from int) bool {
	prefix = strings.ToLower(prefix)
	for i := 0; i < len(m.options); i++ {
		j := (from + i) % len(m.options)
		o := m.options[j]
		if !o.disabled && strings.HasPrefix(strings.ToLower(o.text), prefix) {
			m.active = j
			m.poke()
			return true
		}
	}
	return false
}

// choose makes the highlighted option the value and closes the list.
func (m *SelectModel) chooseActive() {
	if m.active < 0 || m.active >= len(m.options) {
		return
	}
	o := m.options[m.active]
	if o.disabled {
		return
	}
	m.SetValue(o.value)
}

// OnChange calls fn with the new value whenever the user chooses an
// option, and after SetValue changes the value.
// The returned function removes the listener.
func (m *SelectModel) OnChange(fn func(value string)) (remove func()) { return m.onChange.Add(fn) }

// OnOpenChange calls fn with true when the list opens and false when it closes.
// The returned function removes the listener.
func (m *SelectModel) OnOpenChange(fn func(open bool)) (remove func()) {
	was := m.IsOpen()
	return m.Overlay.OnChange(func() {
		if now := m.IsOpen(); now != was {
			was = now
			fn(now)
		}
	})
}
