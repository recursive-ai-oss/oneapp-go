package kit

import "recursiveai.org/go/oneui"

// Checkbox is a button with role=checkbox. Click and Space request the
// opposite value. With OnChange set it is controlled: it shows only
// Checked, so a parent can refuse the change. Without it, it keeps its own
// state, starting from Checked.
type Checkbox struct {
	oneui.Base
	// ID is the element's id, so a Label's For can activate it.
	ID string `oneui:"param"`
	// Checked is the value shown (and, uncontrolled, its starting value).
	Checked bool `oneui:"param"`
	// Disabled dims the box to 50 %, blocks its events and takes it out of the Tab order.
	Disabled bool `oneui:"param"`
	// Invalid draws the destructive border and sets aria-invalid.
	Invalid bool `oneui:"param"`
	// Label is the accessible name when no visible label names the box.
	Label string `oneui:"param"`
	// OnChange makes the box controlled; it receives the requested value.
	OnChange func(bool) `oneui:"param"`
}

// state is the data-state attribute: checked or unchecked.
func (c *Checkbox) state() string { return checkState(c.Checked) }

// ariaChecked is the aria-checked attribute.
func (c *Checkbox) ariaChecked() string { return boolString(c.Checked) }

// invalidAttr is the aria-invalid attribute: "true" or absent.
func (c *Checkbox) invalidAttr() string {
	return invalidAttr(c.Invalid || fieldInvalid(&c.Base, c.ID))
}

// toggle requests the opposite value.
func (c *Checkbox) toggle() {
	if c.Disabled {
		return
	}
	want := !c.Checked
	if c.OnChange != nil {
		c.OnChange(want)
		return
	}
	c.SetChecked(want)
}

// Switch is a toggle: a button with role=switch, controlled like Checkbox.
type Switch struct {
	oneui.Base
	// ID is the element's id, so a Label's For can activate it.
	ID string `oneui:"param"`
	// Checked is the value shown (and, uncontrolled, its starting value).
	Checked bool `oneui:"param"`
	// Disabled dims the switch to 50 %, blocks its events and takes it out of the Tab order.
	Disabled bool `oneui:"param"`
	// Size is "" or "default" (32 x 18.4 px), or "sm" (24 x 14 px).
	Size Size `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnChange makes the switch controlled; it receives the requested value.
	OnChange func(bool) `oneui:"param"`
}

// classes is the element's class list.
func (s *Switch) classes() string { return "switch size-" + orDefault(s.Size) }

// state is the data-state attribute: checked or unchecked.
func (s *Switch) state() string { return checkState(s.Checked) }

// ariaChecked is the aria-checked attribute.
func (s *Switch) ariaChecked() string { return boolString(s.Checked) }

// toggle requests the opposite value.
func (s *Switch) toggle() {
	if s.Disabled {
		return
	}
	want := !s.Checked
	if s.OnChange != nil {
		s.OnChange(want)
		return
	}
	s.SetChecked(want)
}

func checkState(b bool) string {
	if b {
		return "checked"
	}
	return "unchecked"
}

func boolString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// OnMounted follows the Field that names the control.
func (c *Checkbox) OnMounted() { followField(&c.Base, c.ID) }
