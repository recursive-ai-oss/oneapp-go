package kit

import "recursiveai.org/go/oneui"

// ButtonGroup joins the buttons in its default slot: role=group. Groups may
// nest.
type ButtonGroup struct {
	oneui.Base
	// Orientation is "" or "horizontal", or "vertical".
	Orientation Orientation `oneui:"param"`
	// Label is the group's accessible name.
	Label string `oneui:"param"`
}

// Field is a form field: the label, the control in the default slot, then its
// description and error. Name the control in For and give it DescribedBy
// For+"-hint". With Invalid or an Error, the control of that ID (Input,
// Textarea, Checkbox, NativeSelect, SelectBox, InputOTP or an InputGroup
// control) is marked invalid too.
type Field struct {
	oneui.Base
	// Orientation is "" or "vertical", "horizontal", or "responsive" (a row
	// when the FieldGroup around it is at least 448 px wide).
	Orientation Orientation `oneui:"param"`
	// Invalid marks the field and its control as wrong; an Error does so as well.
	Invalid bool `oneui:"param"`
	// Disabled dims the field.
	Disabled bool `oneui:"param"`
	// For is the control's id.
	For string `oneui:"param"`
	// Label, Description and Error are the texts; empty ones are left out.
	Label       string `oneui:"param"`
	Description string `oneui:"param"`
	Error       string `oneui:"param"`
}

// hintID and ErrorID are the ids of the description and error elements.
func (f *Field) hintID() string  { return f.For + "-hint" }
func (f *Field) errorID() string { return f.For + "-error" }

// hasHint and HasError report which texts are shown.
func (f *Field) hasHint() bool  { return f.Description != "" }
func (f *Field) hasError() bool { return f.Error != "" }

// Sidebar is a column of page buttons beside the content in its default slot.
// Its trigger, and Ctrl or Meta with Key, collapse and expand it.
type Sidebar struct {
	oneui.Base
	// Label names the navigation.
	Label string `oneui:"param"`
	// Items are the page buttons; an item's ID is its button's id.
	Items []ActionItem `oneui:"param"`
	// Active is the value of the current page's item.
	Active string `oneui:"param"`
	// OnSelect hears a pressed item's value.
	OnSelect func(string) `oneui:"param"`
	// Key is the shortcut letter; empty means "b".
	Key string `oneui:"param"`

	// collapsed narrows the sidebar.
	collapsed bool

	list choices
}

// rows are the buttons as shown.
func (s *Sidebar) rows() []*choiceRow {
	rows := s.list.sync(s.Items)
	for _, r := range rows {
		r.On = r.Value == s.Active
	}
	return rows
}

// state is the data-state attribute: expanded or collapsed.
func (s *Sidebar) state() string {
	if s.collapsed {
		return "collapsed"
	}
	return "expanded"
}

// expanded is the trigger's aria-expanded value.
func (s *Sidebar) expanded() string { return boolString(!s.collapsed) }

func (s *Sidebar) toggle() { setState(&s.Base, &s.collapsed, !s.collapsed) }

func (s *Sidebar) shortcut(e *oneui.Event) {
	key := s.Key
	if key == "" {
		key = "b"
	}
	if e.Key == key && e.Modifiers&commandModifiers != 0 {
		e.PreventDefault()
		s.toggle()
	}
}

func (s *Sidebar) pick(r *choiceRow) {
	if !r.Disabled && s.OnSelect != nil {
		s.OnSelect(r.Value)
	}
}

// orientationName is the data-orientation attribute.
func (g *ButtonGroup) orientationName() string {
	if g.Orientation == "vertical" {
		return "vertical"
	}
	return "horizontal"
}

// hasLabel reports whether the field draws its own label.
func (f *Field) hasLabel() bool { return f.Label != "" }

// invalidName is the data-invalid attribute.
func (f *Field) invalidName() string {
	linkOf(f.Context(), f.For).set(f.invalid())
	return invalidAttr(f.invalid())
}

// invalid reports a wrong value: the Field was told so, or has an error to show.
func (f *Field) invalid() bool { return f.Invalid || f.Error != "" }

// classes is the element's class list.
func (f *Field) classes() string {
	c := "field"
	switch f.Orientation {
	case "horizontal", "responsive":
		c += " " + string(f.Orientation)
	}
	if f.invalid() {
		c += " invalid"
	}
	if f.Disabled {
		c += " disabled"
	}
	return c
}

// fieldCSS lays a responsive field out by the width of the FieldGroup around
// it; component stylesheets have no container queries.
const fieldCSS = `[data-slot="field-group"]{container-type:inline-size}
@container (min-width:448px){[data-slot="field"][data-orientation="responsive"]{flex-direction:row;align-items:center}}`

// OnMounted adds the responsive layout's style sheet.
func (f *Field) OnMounted() {
	if l := linkOf(f.Context(), f.For); l != nil {
		l.set(f.invalid())
		f.AtDispose(func() { l.set(false) })
	}
	if f.Orientation == "responsive" {
		f.Context().AddStyleSheet("kit-field", fieldCSS)
	}
}

func (s *Sidebar) isCollapsed() bool { return s.collapsed }
