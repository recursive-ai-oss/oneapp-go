package kit

import "recursiveai.org/go/oneui"

// RadioGroup is a set of radios of which one is checked. Arrow keys move the
// check and the focus, wrapping over disabled radios (WAI-ARIA Authoring
// Practices, radio group). Each radio has a label that activates it.
type RadioGroup struct {
	oneui.Base
	// Options are the radios; an option's ID is the radio's element id.
	Items []ActionItem `oneui:"param"`
	// Value is the checked option's value.
	Value string `oneui:"param"`
	// Label is the group's accessible name.
	Label string `oneui:"param"`
	// OnChange makes the group controlled; without it the group keeps
	// its own value, starting from Value.
	OnChange func(string) `oneui:"param"`
	// Orientation is "" or "vertical", or "horizontal".
	Orientation Orientation `oneui:"param"`

	list choices
	own  *string
}

func (g *RadioGroup) current() string {
	if g.own != nil && g.OnChange == nil {
		return *g.own
	}
	return g.Value
}

// rows are the radios as shown.
func (g *RadioGroup) rows() []*choiceRow {
	rows := g.list.sync(g.Items)
	var tab *choiceRow
	for _, r := range rows {
		r.On, r.Cur = r.Value == g.current(), false
		if r.On && !r.Disabled {
			tab = r
		}
	}
	if tab == nil {
		tab = g.list.first()
	}
	if tab != nil {
		tab.Cur = true
	}
	return rows
}

func (g *RadioGroup) choose(r *choiceRow) {
	if r.Disabled || r.Value == g.current() {
		return
	}
	v := r.Value
	if g.OnChange != nil {
		g.OnChange(v)
	} else {
		g.own = &v
	}
	g.InvalidateAll()
}

func (g *RadioGroup) key(r *choiceRow, e *oneui.Event) {
	d := arrowStep(e.Key)
	if d == 0 {
		return
	}
	e.PreventDefault()
	if to := g.list.step(r, d); to != nil {
		g.choose(to)
		_ = to.Ref.Focus()
	}
}

// classes is the group's class list.
func (g *RadioGroup) classes() string {
	if g.Orientation == "horizontal" {
		return "radios horizontal"
	}
	return "radios"
}
