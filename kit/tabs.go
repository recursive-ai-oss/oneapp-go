package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneui"
)

// TabsModel is the state of one set of tabs. The app owns it, passes the same
// one to every part, may set Value from code and hears changes with OnChange.
// The zero value has no tab selected and is ready to use. All members are for
// the UI thread.
type TabsModel struct {
	value    string
	vertical bool
	onChange listen.List[func(string)]
	subs     listen.List[func()]
	tabs     []*tabEntry
}

type tabEntry struct {
	value    string
	disabled func() bool
	ref      *oneui.ElementRef
}

// NewTabsModel returns a model whose selected tab is value.
func NewTabsModel(value string) *TabsModel {
	return &TabsModel{value: value}
}

// Value is the selected tab's value.
func (m *TabsModel) Value() string {
	if m == nil {
		return ""
	}
	return m.value
}

// SetValue selects a tab from code. Selecting the selected tab does nothing.
func (m *TabsModel) SetValue(v string) {
	if m == nil || m.value == v {
		return
	}
	m.value = v
	for f := range m.subs.All() {
		f()
	}
	for f := range m.onChange.All() {
		f(v)
	}
}

// OnChange calls f after the selection changes, from a click, a key or
// SetValue. The returned function removes the listener.
func (m *TabsModel) OnChange(f func(string)) (remove func()) {
	if m == nil {
		return func() {}
	}
	return m.onChange.Add(f)
}

// SetVertical makes Up and Down (instead of Left and Right) move between tabs.
func (m *TabsModel) SetVertical(v bool) {
	if m != nil {
		m.vertical = v
	}
}

func (m *TabsModel) subscribe(f func()) (cancel func()) {
	if m == nil {
		return func() {}
	}
	return m.subs.Add(f)
}

func (m *TabsModel) register(e *tabEntry) (cancel func()) {
	if m == nil {
		return func() {}
	}
	m.tabs = append(m.tabs, e)
	return func() {
		for i, t := range m.tabs {
			if t == e {
				m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
				return
			}
		}
	}
}

// move selects and focuses the enabled tab at offset from the current one (wrapping),
// or the first (to < 0) or last (to > 0) when absolute.
func (m *TabsModel) move(from *tabEntry, step int, absolute bool) {
	if m == nil {
		return
	}
	var enabled []*tabEntry
	for _, t := range m.tabs {
		if !t.disabled() {
			enabled = append(enabled, t)
		}
	}
	if len(enabled) == 0 {
		return
	}
	idx := 0
	switch {
	case absolute && step < 0:
		idx = 0
	case absolute:
		idx = len(enabled) - 1
	default:
		cur := -1
		for i, t := range enabled {
			if t == from {
				cur = i
			}
		}
		if cur < 0 {
			cur = 0
		}
		idx = ((cur+step)%len(enabled) + len(enabled)) % len(enabled)
	}
	t := enabled[idx]
	m.SetValue(t.value)
	if t.ref.IsBound() {
		_ = t.ref.Focus()
	}
}

// Tabs is the root of a set of tabs. Every part (Tabs, TabsList, TabsTrigger,
// TabsContent) takes the same Model.
type Tabs struct {
	oneui.Base
	// Model is the shared selection state.
	Model *TabsModel `oneui:"param"`
}

// TabsList holds the triggers: role=tablist.
type TabsList struct {
	oneui.Base
	// Model is the shared selection state.
	Model *TabsModel `oneui:"param"`
	// Variant is "" or "default" (a muted pill), or "line" (an underline).
	Variant TabsVariant `oneui:"param"`
}

// classes is the element's class list.
func (l *TabsList) classes() string { return "list variant-" + orDefault(l.Variant) }

// orientation is the aria-orientation attribute.
func (l *TabsList) orientation() string {
	if l.Model != nil && l.Model.vertical {
		return "vertical"
	}
	return ""
}

// TabsTrigger is one tab: role=tab. The selected trigger has tabindex 0 and
// aria-selected=true, the others tabindex -1.
type TabsTrigger struct {
	oneui.Base
	// Model is the shared selection state.
	Model *TabsModel `oneui:"param"`
	// Value names the tab.
	Value string `oneui:"param"`
	// ID is the element's id.
	ID string `oneui:"param"`
	// Disabled makes the tab unselectable and skipped by the arrow keys.
	Disabled bool `oneui:"param"`
	// Line draws the selected tab with an underline, for a list of the line variant.
	Line bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Ref    oneui.ElementRef
	cancel []func()
}

// OnMounted subscribes the trigger to its model.
func (t *TabsTrigger) OnMounted() {
	e := &tabEntry{value: t.Value, disabled: func() bool { return t.Disabled }, ref: &t.Ref}
	t.cancel = []func(){t.Model.register(e), t.Model.subscribe(t.InvalidateAll)}
}

// OnDisposed unsubscribes the trigger.
func (t *TabsTrigger) OnDisposed() {
	for _, c := range t.cancel {
		c()
	}
	t.cancel = nil
}

// selected reports whether this tab is selected.
func (t *TabsTrigger) selected() bool { return t.Model.Value() == t.Value }

// ariaSelected is the aria-selected attribute.
func (t *TabsTrigger) ariaSelected() string { return boolString(t.selected()) }

// tabIndex is the roving tabindex: 0 for the selected tab, -1 for the rest.
func (t *TabsTrigger) tabIndex() string {
	if t.selected() {
		return "0"
	}
	return "-1"
}

// ariaDisabled is the aria-disabled attribute: "true" or absent.
func (t *TabsTrigger) ariaDisabled() string { return invalidAttr(t.Disabled) }

// state is the data-state attribute.
func (t *TabsTrigger) state() string {
	if t.selected() {
		return "active"
	}
	return "inactive"
}

// classes is the element's class list.
func (t *TabsTrigger) classes() string {
	if t.Line {
		return "trigger line"
	}
	return "trigger"
}

// select selects the tab.
func (t *TabsTrigger) selectTab() {
	if !t.Disabled {
		t.Model.SetValue(t.Value)
	}
}

// key moves the selection with the arrow keys, Home and End.
func (t *TabsTrigger) key(e *oneui.Event) {
	prev, next := "ArrowLeft", "ArrowRight"
	if t.Model != nil && t.Model.vertical {
		prev, next = "ArrowUp", "ArrowDown"
	}
	entry := &tabEntry{}
	if t.Model != nil {
		for _, x := range t.Model.tabs {
			if x.ref == &t.Ref {
				entry = x
			}
		}
	}
	switch e.Key {
	case prev:
		t.Model.move(entry, -1, false)
	case next:
		t.Model.move(entry, 1, false)
	case "Home":
		t.Model.move(entry, -1, true)
	case "End":
		t.Model.move(entry, 1, true)
	default:
		return
	}
	e.PreventDefault()
}

// TabsContent is a tab's panel: role=tabpanel, present only while its tab is
// selected.
type TabsContent struct {
	oneui.Base
	// Model is the shared selection state.
	Model *TabsModel `oneui:"param"`
	// Value names the tab the panel belongs to.
	Value string `oneui:"param"`
	// ID is the element's id.
	ID string `oneui:"param"`

	cancel func()
}

// OnMounted subscribes the panel to its model.
func (t *TabsContent) OnMounted() { t.cancel = t.Model.subscribe(t.InvalidateAll) }

// OnDisposed unsubscribes the panel.
func (t *TabsContent) OnDisposed() {
	if t.cancel != nil {
		t.cancel()
	}
}

// selected reports whether the panel's tab is selected.
func (t *TabsContent) selected() bool { return t.Model.Value() == t.Value }
