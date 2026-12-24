package gallery

import (
	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

// Profile is a small settings form made from kit components.
type Profile struct {
	oneui.Base
	// Name is the text field's value.
	Name string `oneui:"state"`
	// Updates is the switch.
	Updates bool `oneui:"state"`
	// Saved says what Save did.
	Saved string `oneui:"state"`

	// A model holds what a select or a dialog is doing; make one per control.
	role    *kit.SelectModel
	confirm *kit.Overlay
}

// NewProfile returns the form with its models.
func NewProfile() *Profile {
	return &Profile{role: kit.NewSelectModel(), confirm: kit.NewOverlay()}
}

// Role is the select's model, for the template.
func (p *Profile) Role() *kit.SelectModel { return p.role }

// Confirm is the dialog's model, for the template.
func (p *Profile) Confirm() *kit.Overlay { return p.confirm }

// Ask opens the dialog.
func (p *Profile) Ask() { p.confirm.Show() }

// Save closes the dialog and reports what was chosen.
func (p *Profile) Save() {
	role, _ := p.role.Value()
	p.SetSaved("Saved " + p.Name + " " + role)
	p.confirm.Hide()
}
