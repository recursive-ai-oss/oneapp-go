package kit

import "recursiveai.org/go/oneui"

// InputGroup is a field with addons inside its border. Put an InputGroupInput
// or InputGroupTextarea and InputGroupAddon parts in it. A click on an addon
// or the border focuses the first control.
type InputGroup struct {
	oneui.Base

	// Set by the template, which binds the element; do not set it.
	Root oneui.ElementRef
}

// Focus focuses the group's first control.
func (g *InputGroup) Focus() { _, _ = g.Root.FocusFirstTabbable() }

// InputGroupAddon is the text, icon or buttons beside or above a group's
// control.
type InputGroupAddon struct {
	oneui.Base
	// Align is "" or "inline-start", "inline-end", "block-start" or "block-end".
	Align AddonAlign `oneui:"param"`
}

// alignName is the data-align attribute.
func (a *InputGroupAddon) alignName() string {
	switch a.Align {
	case "inline-end", "block-start", "block-end":
		return string(a.Align)
	}
	return "inline-start"
}

// InputGroupInput is the input of an InputGroup.
type InputGroupInput struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Type is the input type; empty means "text".
	Type string `oneui:"param"`
	// Value is the text shown.
	Value string `oneui:"param"`
	// Placeholder is shown while the input is empty.
	Placeholder string `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// Disabled blocks the input.
	Disabled bool `oneui:"param"`
	// Invalid marks the input and draws the group's destructive border.
	Invalid bool `oneui:"param"`
	// OnChange receives the text as it is typed.
	OnChange func(string) `oneui:"param"`
}

// inputType is the type attribute.
func (i *InputGroupInput) inputType() string {
	if i.Type == "" {
		return "text"
	}
	return i.Type
}

// invalidAttr is the aria-invalid attribute.
func (i *InputGroupInput) invalidAttr() string {
	return invalidAttr(i.Invalid || fieldInvalid(&i.Base, i.ID))
}

// typed reports the new text.
func (i *InputGroupInput) typed(e *oneui.Event) {
	if i.OnChange != nil {
		i.OnChange(e.Value)
	}
}

// clicked keeps a click on the control from moving focus elsewhere in the group.
func (i *InputGroupInput) clicked(e *oneui.Event) { e.StopPropagation() }

// InputGroupTextarea is the multi-line control of an InputGroup.
type InputGroupTextarea struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Value is the text shown.
	Value string `oneui:"param"`
	// Placeholder is shown while the control is empty.
	Placeholder string `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// Disabled blocks the control.
	Disabled bool `oneui:"param"`
	// Invalid marks the control and draws the group's destructive border.
	Invalid bool `oneui:"param"`
	// OnChange receives the text as it is typed.
	OnChange func(string) `oneui:"param"`
}

// invalidAttr is the aria-invalid attribute.
func (i *InputGroupTextarea) invalidAttr() string {
	return invalidAttr(i.Invalid || fieldInvalid(&i.Base, i.ID))
}

// typed reports the new text.
func (i *InputGroupTextarea) typed(e *oneui.Event) {
	if i.OnChange != nil {
		i.OnChange(e.Value)
	}
}

// clicked keeps a click on the control from moving focus elsewhere in the group.
func (i *InputGroupTextarea) clicked(e *oneui.Event) { e.StopPropagation() }

// InputGroupButton is a small button inside an InputGroup.
type InputGroupButton struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Label names a button that has only an icon.
	Label string `oneui:"param"`
	// Variant is "" or "ghost", or "secondary".
	Variant ButtonVariant `oneui:"param"`
	// Size is "" or "xs", or "icon-xs" (a 24 px square).
	Size Size `oneui:"param"`
	// Disabled dims the button and blocks its events.
	Disabled bool `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// classes is the element's class list.
func (b *InputGroupButton) classes() string {
	return "button variant-" + orDefault(b.Variant) + " size-" + orDefault(b.Size)
}

func (b *InputGroupButton) press(e *oneui.Event) {
	e.StopPropagation()
	if !b.Disabled && b.OnClick != nil {
		b.OnClick()
	}
}

// InputGroupText is plain text inside an addon.
type InputGroupText struct{ oneui.Base }

// NativeSelect is the system's select in the kit's look; write option and
// optgroup elements inside it. Pass Value and OnChange for two-way use.
type NativeSelect struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Name is the form field name.
	Name string `oneui:"param"`
	// Value is the chosen option's value.
	Value string `oneui:"param"`
	// Size is "" or "default" (32 px), or "sm" (28 px).
	Size Size `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// Required marks the field as required.
	Required bool `oneui:"param"`
	// Invalid draws the destructive border and sets aria-invalid.
	Invalid bool `oneui:"param"`
	// Disabled blocks the control.
	Disabled bool `oneui:"param"`
	// OnChange receives the chosen value.
	OnChange func(string) `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Ref   oneui.ElementRef
	shown string
}

// classes is the element's class list.
func (s *NativeSelect) classes() string { return "select size-" + orDefault(s.Size) }

// invalidAttr is the aria-invalid attribute.
func (s *NativeSelect) invalidAttr() string {
	return invalidAttr(s.Invalid || fieldInvalid(&s.Base, s.ID))
}

// changed reports the chosen value.
func (s *NativeSelect) changed(e *oneui.Event) {
	s.shown = e.Value
	if s.OnChange != nil {
		s.OnChange(e.Value)
	}
}

// sync selects the option Value names, when it changes. With no Value the
// system's choice, the first option, stays.
func (s *NativeSelect) sync() string {
	if s.Value != s.shown && s.Value != "" && s.Ref.IsBound() {
		s.shown = s.Value
		s.Context().SetProperty(s.Ref.Node(), "value", s.Value)
	}
	return s.Value
}

// OnMounted selects the starting value, once the options are in the document.
func (s *NativeSelect) OnMounted() {
	followField(&s.Base, s.ID)
	if s.Value != "" {
		_, _ = s.SetTimeout(0, func() { s.sync() })
	}
}

// FieldSet groups related fields under a FieldLegend.
type FieldSet struct{ oneui.Base }

// FieldLegend is the title of a FieldSet.
type FieldLegend struct{ oneui.Base }

// FieldGroup is a column of fields; a responsive Field lays itself out by its
// width.
type FieldGroup struct{ oneui.Base }

// FieldContent is the column beside a control that holds its label and
// description.
type FieldContent struct{ oneui.Base }

// FieldLabel labels a control.
type FieldLabel struct {
	oneui.Base
	// For is the id of the control.
	For string `oneui:"param"`
}

// FieldTitle is a heading that looks like a label and labels nothing.
type FieldTitle struct{ oneui.Base }

// FieldDescription is a field's help text.
type FieldDescription struct{ oneui.Base }

// FieldSeparator is a rule between fields.
type FieldSeparator struct{ oneui.Base }

// FieldError is a field's error message: role=alert.
type FieldError struct{ oneui.Base }

// OnMounted follows the Field that names the control.
func (i *InputGroupInput) OnMounted() { followField(&i.Base, i.ID) }

// OnMounted follows the Field that names the control.
func (i *InputGroupTextarea) OnMounted() { followField(&i.Base, i.ID) }
