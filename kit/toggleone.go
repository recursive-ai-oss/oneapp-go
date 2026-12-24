package kit

import "recursiveai.org/go/oneui"

// Toggle is a button with two states, shown as aria-pressed. With
// OnChange set it is controlled: it shows only Pressed. Without it, it
// keeps its own state, starting from Pressed.
type Toggle struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Pressed is the state shown (and, uncontrolled, the starting state).
	Pressed bool `oneui:"param"`
	// Disabled dims the toggle and blocks its events.
	Disabled bool `oneui:"param"`
	// Variant is "" or "default", or "outline".
	Variant ToggleVariant `oneui:"param"`
	// Size is "" or "default" (32 px), "sm" (28 px) or "lg" (36 px).
	Size Size `oneui:"param"`
	// Label names a toggle that has only an icon.
	Label string `oneui:"param"`
	// OnChange receives the requested state.
	OnChange func(bool) `oneui:"param"`

	own *bool
}

func (t *Toggle) on() bool {
	if t.own != nil && t.OnChange == nil {
		return *t.own
	}
	return t.Pressed
}

// ariaPressed is the aria-pressed attribute.
func (t *Toggle) ariaPressed() string { return boolString(t.on()) }

// classes is the element's class list.
func (t *Toggle) classes() string {
	return "toggle variant-" + orDefault(t.Variant) + " size-" + orDefault(t.Size)
}

// press requests the opposite state.
func (t *Toggle) press() {
	if t.Disabled {
		return
	}
	want := !t.on()
	if t.OnChange != nil {
		t.OnChange(want)
	} else {
		t.own = &want
	}
	t.InvalidateAll()
}

// ButtonGroupSeparator is the line between two parts of a ButtonGroup.
type ButtonGroupSeparator struct {
	oneui.Base
	// Orientation is the orientation of the group it is in: "" or
	// "horizontal", or "vertical". The line runs across it.
	Orientation Orientation `oneui:"param"`
}

// ariaOrientation is the aria-orientation attribute.
func (s *ButtonGroupSeparator) ariaOrientation() string {
	if s.Orientation == "vertical" {
		return "horizontal"
	}
	return "vertical"
}

// ButtonGroupText is a label joined to the buttons of a group.
type ButtonGroupText struct{ oneui.Base }
