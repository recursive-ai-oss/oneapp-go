package kit

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// Input is a single-line text field. It is two-way: pass Value and
// OnChange, and set Value from the callback.
type Input struct {
	oneui.Base
	// ID is the element's id, so a Label's For can name it.
	ID string `oneui:"param"`
	// Name is the form field name.
	Name string `oneui:"param"`
	// Type is the input type ("text" when empty): "email", "password", ...
	Type string `oneui:"param"`
	// Value is the text shown.
	Value string `oneui:"param"`
	// Placeholder is shown while the field is empty.
	Placeholder string `oneui:"param"`
	// Label is the accessible name when no Label names the field.
	Label string `oneui:"param"`
	// DescribedBy is the id of the element that describes the field.
	DescribedBy string `oneui:"param"`
	// Disabled dims the field to 50 %, blocks its events and takes it out of the Tab order.
	Disabled bool `oneui:"param"`
	// ReadOnly shows the value but refuses edits.
	ReadOnly bool `oneui:"param"`
	// Required marks the field as required.
	Required bool `oneui:"param"`
	// Invalid draws the field with the destructive border and sets aria-invalid.
	Invalid bool `oneui:"param"`
	// OnChange is called with the new text after each edit.
	OnChange func(string) `oneui:"param"`
	// OnSubmit is called with the text when Enter is pressed in the field (HTML's implicit
	// submission). Ctrl, Alt and Meta with Enter do not submit. A disabled or read-only field never submits.
	OnSubmit func(string) `oneui:"param"`

	// edited is the text of the last edit, and typedFrom the Value parameter at that time: while
	// the parent has not echoed the edit back, typed is what the field shows.
	typed, typedFrom string
	edited           bool
}

// inputType is the type attribute.
func (i *Input) inputType() string {
	if i.Type == "" {
		return "text"
	}
	return i.Type
}

// invalidAttr is the aria-invalid attribute: "true" or absent.
func (i *Input) invalidAttr() string {
	return invalidAttr(i.Invalid || fieldInvalid(&i.Base, i.ID))
}

// onInput handles an input event.
func (i *Input) onInput(e *oneui.Event) {
	i.typed, i.typedFrom, i.edited = e.Value, i.Value, true
	if i.OnChange != nil {
		i.OnChange(e.Value)
	}
}

// keyed handles a keydown event: Enter submits.
func (i *Input) keyed(e *oneui.Event) {
	if e.Key != "Enter" || i.Disabled || i.ReadOnly || i.OnSubmit == nil || e.Modifiers&(changeset.ModControl|changeset.ModAlt|changeset.ModMeta) != 0 {
		return
	}
	text := i.Value
	if i.edited && i.Value == i.typedFrom {
		text = i.typed
	}
	i.OnSubmit(text)
}

// Textarea is a multi-line text field, at least 64 px high. Its parameters are
// those of Input, without Type.
type Textarea struct {
	oneui.Base
	// ID is the element's id, so a Label's For can name it.
	ID string `oneui:"param"`
	// Name is the form field name.
	Name string `oneui:"param"`
	// Value is the text shown.
	Value string `oneui:"param"`
	// Placeholder is shown while the field is empty.
	Placeholder string `oneui:"param"`
	// Label is the accessible name when no Label names the field.
	Label string `oneui:"param"`
	// DescribedBy is the id of the element that describes the field.
	DescribedBy string `oneui:"param"`
	// Disabled dims the field to 50 %, blocks its events and takes it out of the Tab order.
	Disabled bool `oneui:"param"`
	// ReadOnly shows the value but refuses edits.
	ReadOnly bool `oneui:"param"`
	// Required marks the field as required.
	Required bool `oneui:"param"`
	// Invalid draws the field with the destructive border and sets aria-invalid.
	Invalid bool `oneui:"param"`
	// OnChange is called with the new text after each edit.
	OnChange func(string) `oneui:"param"`
}

// invalidAttr is the aria-invalid attribute: "true" or absent.
func (t *Textarea) invalidAttr() string {
	return invalidAttr(t.Invalid || fieldInvalid(&t.Base, t.ID))
}

// onInput handles an input event.
func (t *Textarea) onInput(e *oneui.Event) {
	if t.OnChange != nil {
		t.OnChange(e.Value)
	}
}

func invalidAttr(b bool) string {
	if b {
		return "true"
	}
	return ""
}

// OnMounted follows the Field that names the control.
func (i *Input) OnMounted() { followField(&i.Base, i.ID) }

// OnMounted follows the Field that names the control.
func (t *Textarea) OnMounted() { followField(&t.Base, t.ID) }
