package kit

import "recursiveai.org/go/oneui"

// AccordionSection is one header of an Accordion and the text under it.
type AccordionSection struct {
	// ID is the section's element id; Value keys it and names it as open.
	ID, Value string
	// Title is the header; Content the text shown while open.
	Title, Content string
	// Disabled headers cannot be opened and are skipped by the keys.
	Disabled bool
}

type accordionRow struct {
	ID, Value      string
	Title, Content string
	Disabled       bool

	Ref  oneui.ElementRef
	Open bool
}

// Expanded is the header's aria-expanded value.
func (r *accordionRow) Expanded() string { return boolString(r.Open) }

// Accordion shows one section at a time under its header. Down, Up, Home and
// End move between enabled headers (WAI-ARIA Authoring Practices, accordion).
type Accordion struct {
	oneui.Base
	// Sections are shown in order.
	Sections []AccordionSection `oneui:"param"`
	// Value is the section open at first.
	Value string `oneui:"param"`
	// Multiple lets several sections be open.
	Multiple bool `oneui:"param"`
	// OpenValues are the sections open at first, with Multiple.
	OpenValues []string `oneui:"param"`
	// KeepOpen stops a click on the open section from closing the last one.
	KeepOpen bool `oneui:"param"`
	// OnChange receives the open sections' values after a change.
	OnChange func([]string) `oneui:"param"`

	rows []*accordionRow
	open map[string]bool
}

// shownRows are the sections as shown.
func (a *Accordion) shownRows() []*accordionRow {
	if a.open == nil {
		a.open = map[string]bool{}
		if a.Value != "" {
			a.open[a.Value] = true
		}
		for _, v := range a.OpenValues {
			if a.Multiple {
				a.open[v] = true
			}
		}
	}
	old := map[string]*accordionRow{}
	for _, r := range a.rows {
		old[r.Value] = r
	}
	a.rows = a.rows[:0:0]
	for _, s := range a.Sections {
		r := old[s.Value]
		if r == nil {
			r = &accordionRow{}
		}
		r.ID, r.Value, r.Title, r.Content, r.Disabled = s.ID, s.Value, s.Title, s.Content, s.Disabled
		r.Open = a.open[s.Value]
		a.rows = append(a.rows, r)
	}
	return a.rows
}

func (a *Accordion) toggle(r *accordionRow) {
	if r.Disabled {
		return
	}
	switch {
	case r.Open && a.KeepOpen && len(a.open) == 1:
		return
	case r.Open:
		delete(a.open, r.Value)
	default:
		if !a.Multiple {
			clear(a.open)
		}
		a.open[r.Value] = true
	}
	a.InvalidateAll()
	if a.OnChange != nil {
		var on []string
		for _, s := range a.Sections {
			if a.open[s.Value] {
				on = append(on, s.Value)
			}
		}
		a.OnChange(on)
	}
}

func (a *Accordion) key(r *accordionRow, e *oneui.Event) {
	var enabled []*accordionRow
	at := 0
	for _, x := range a.rows {
		if !x.Disabled {
			if x == r {
				at = len(enabled)
			}
			enabled = append(enabled, x)
		}
	}
	n := len(enabled)
	switch e.Key {
	case "ArrowDown":
		at = (at + 1) % n
	case "ArrowUp":
		at = (at + n - 1) % n
	case "Home":
		at = 0
	case "End":
		at = n - 1
	default:
		return
	}
	e.PreventDefault()
	_ = enabled[at].Ref.Focus()
}
