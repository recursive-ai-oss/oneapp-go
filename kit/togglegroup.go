package kit

import "recursiveai.org/go/oneui"

// ToggleGroup is a row of toggle buttons. The arrow keys move the focus
// without changing what is on (WAI-ARIA Authoring Practices, toolbar).
type ToggleGroup struct {
	oneui.Base
	// ID is the group's element id.
	ID string `oneui:"param"`
	// Label is the group's accessible name.
	Label string `oneui:"param"`
	// Items are the toggles.
	Items []ActionItem `oneui:"param"`
	// Value holds the values on at first.
	Value []string `oneui:"param"`
	// OnChange hears the values on after a toggle.
	OnChange func([]string) `oneui:"param"`
	// Single keeps at most one item on.
	Single bool `oneui:"param"`
	// Variant is "" or "default", or "outline".
	Variant ToggleVariant `oneui:"param"`
	// Size is "" or "default", "sm" or "lg".
	Size Size `oneui:"param"`
	// Orientation is "" or "horizontal", or "vertical".
	Orientation Orientation `oneui:"param"`
	// Spacing is the gap between items in units of 4 px; zero means 1.
	Spacing int `oneui:"param"`
	// Joined removes the gap and joins the items' borders.
	Joined bool `oneui:"param"`

	list choices
	on   map[string]bool
	cur  *choiceRow
}

// rows are the toggles as shown.
func (g *ToggleGroup) rows() []*choiceRow {
	if g.on == nil {
		g.on = map[string]bool{}
		for _, v := range g.Value {
			g.on[v] = true
		}
	}
	rows := g.list.sync(g.Items)
	if g.cur == nil {
		g.cur = g.list.first()
	}
	for _, r := range rows {
		r.On, r.Cur = g.on[r.Value], r == g.cur
	}
	return rows
}

func (g *ToggleGroup) toggle(r *choiceRow) {
	on := !g.on[r.Value]
	if g.Single {
		clear(g.on)
	}
	g.on[r.Value] = on
	g.cur = r
	g.InvalidateAll()
	if g.OnChange != nil {
		var on []string
		for _, x := range g.list.rows {
			if g.on[x.Value] {
				on = append(on, x.Value)
			}
		}
		g.OnChange(on)
	}
}

func (g *ToggleGroup) key(r *choiceRow, e *oneui.Event) {
	d := arrowStep(e.Key)
	if d == 0 {
		return
	}
	e.PreventDefault()
	if to := g.list.step(r, d); to != nil {
		g.cur = to
		g.InvalidateAll()
		_ = to.Ref.Focus()
	}
}

// classes is the group's class list.
func (g *ToggleGroup) classes() string {
	c := "toggles"
	if g.Orientation == "vertical" {
		c += " vertical"
	}
	if g.Joined {
		c += " joined"
	}
	return c
}

// gap is the space between the items.
func (g *ToggleGroup) gap() string {
	switch {
	case g.Joined:
		return "0px"
	case g.Spacing > 0:
		return num(float64(4*g.Spacing)) + "px"
	}
	return "4px"
}

// itemClasses is each item's class list.
func (g *ToggleGroup) itemClasses() string {
	return "toggle variant-" + orDefault(g.Variant) + " size-" + orDefault(g.Size)
}
