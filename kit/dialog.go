package kit

import (
	"recursiveai.org/go/oneui"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Dialog is a modal dialog: a centred panel over a dimmed backdrop. It opens
// and closes with its Model; the panel is the default slot.
//
// Focus moves into the panel when it opens (to the first control Tab
// reaches, else to the panel itself) and returns to the control that had it
// when it closes. Tab and Shift+Tab wrap inside the panel. Escape closes the
// dialog; so does a press on the backdrop, unless KeepOpen is set. The panel
// has role "dialog" (or Role), aria-modal and the accessible name Label.
type Dialog struct {
	oneui.Base
	// Model is the *Overlay that holds the open state. Without one the
	// dialog keeps its own, which only its own controls can change.
	Model *Overlay `oneui:"param"`
	// Role is the ARIA role of the panel: "dialog" (the default) or
	// "alertdialog".
	Role string `oneui:"param"`
	// Label is the panel's accessible name.
	Label string `oneui:"param"`
	// LabelledBy and DescribedBy are element ids naming and describing the
	// panel; DialogTitle and DialogDescription make them from DialogID.
	LabelledBy  string `oneui:"param"`
	DescribedBy string `oneui:"param"`
	// MaxWidth is the panel's CSS max-width; the default is 512px.
	MaxWidth string `oneui:"param"`
	// Side attaches the panel to an edge of the window as a sheet: "left" or
	// "right"; empty centres it.
	Side Side `oneui:"param"`
	// HideClose leaves out the close button in the panel's corner.
	HideClose bool `oneui:"param"`
	// KeepOpen stops a press on the backdrop from closing the dialog.
	KeepOpen bool `oneui:"param"`
	// ID is the panel's id.
	ID string `oneui:"param"`
	// Kind is "" for a centred dialog, or "sheet" or "drawer" for a panel on
	// the edge named by Side.
	Kind DialogKind `oneui:"param"`

	// open mirrors the model.
	open bool

	// Set by the template, which binds the elements; do not set them.
	Root, Panel oneui.ElementRef
	own         *Overlay
	prev        oneui.NodeID
	entry       focusEntry
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

// rootClasses is the backdrop container's class list.
func (d *Dialog) rootClasses() string {
	if d.Side == "" {
		return "root"
	}
	if d.Kind == "drawer" {
		return "root sheet drawer side-" + string(d.Side)
	}
	return "root sheet side-" + string(d.Side)
}

// roleName is the panel's role, "dialog" unless Role says otherwise.
func (d *Dialog) roleName() string {
	if d.Role == "" {
		return "dialog"
	}
	return d.Role
}

func (d *Dialog) model() *Overlay {
	if d.Model != nil {
		return d.Model
	}
	if d.own == nil {
		d.own = NewOverlay()
	}
	return d.own
}

// OnMounted follows the model.
func (d *Dialog) OnMounted() {
	m := d.model()
	cancel := m.OnChange(d.sync)
	d.AtDispose(cancel)
	d.sync()
}

func (d *Dialog) sync() {
	open := d.model().IsOpen()
	if open == d.open {
		return
	}
	// Registered first: outside a batch SetOpen commits at once.
	if open {
		d.Context().AfterCommit(d.opened)
	} else {
		d.Context().AfterCommit(d.closed)
	}
	setState(&d.Base, &d.open, open)
	if d.OnOpenChange != nil {
		d.OnOpenChange(open)
	}
}

// opened remembers who had focus, then moves it into the panel, in the commit
// that shows it, so that a key pressed right after opening reaches the dialog.
func (d *Dialog) opened() {
	if !d.open {
		return
	}
	d.prev, _ = d.Context().ActiveElement()
	d.entry.enter(&d.Panel)
}

// panelFocus completes the move into the panel where [Dialog] could only
// focus the panel itself.
func (d *Dialog) panelFocus(e *oneui.Event) { d.entry.focused(&d.Panel, e) }

// closed runs after the panel is gone: give focus back.
func (d *Dialog) closed() {
	d.entry = focusEntry{}
	restoreFocus(d.Context(), d.prev)
	d.prev = 0
}

// Close asks the model to close the dialog.
func (d *Dialog) Close() { d.model().Hide() }

// onBackdrop closes the dialog on a press outside the panel. The press is
// kept from moving focus out of the dialog.
func (d *Dialog) onBackdrop(e *oneui.Event) {
	e.PreventDefault()
	if !d.KeepOpen {
		d.Close()
	}
}

// onKey handles Escape and the Tab trap. The listener sits on the root, so
// keys reach it from every control in the panel and from the backdrop.
func (d *Dialog) onKey(e *oneui.Event) {
	switch e.Key {
	case "Escape":
		e.PreventDefault()
		d.Close()
	case "Tab":
		trapTab(d.Context(), &d.Panel, e)
	}
}

// overlaySlot is the backdrop's data-slot.
func (d *Dialog) overlaySlot() string {
	if d.Kind == "" {
		return "dialog-overlay"
	}
	return string(d.Kind) + "-overlay"
}

// handle reports whether the panel draws a grab handle.
func (d *Dialog) handle() bool { return d.Kind == "drawer" && d.Side == "bottom" }

func (d *Dialog) isOpen() bool { return d.open }
