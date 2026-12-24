package kit

import (
	"math"

	"recursiveai.org/go/oneui"
)

// Resizable is two panels, the "first" and "second" slots, with a handle
// between them that the pointer drags and the arrow keys move by 5 %
// (WAI-ARIA Authoring Practices, window splitter).
type Resizable struct {
	oneui.Base
	// Orientation is Horizontal (the default) or Vertical, which stacks the panels; the default puts them side by side.
	Orientation Orientation `oneui:"param"`
	// Size is the first panel's share in percent at first; 0 means 50.
	Size float64 `oneui:"param"`
	// Min and Max bound the share; a Max of 0 means 100.
	Min float64 `oneui:"param"`
	Max float64 `oneui:"param"`
	// Label is the handle's accessible name.
	Label string `oneui:"param"`
	// OnResize hears the first panel's share.
	OnResize func(float64) `oneui:"param"`

	// Set by the template, which binds the elements; do not set them.
	Root, Handle oneui.ElementRef
	share        *float64

	// dragging is set while the handle is being dragged.
	// HandleID, FirstID and SecondID are the ids of the handle and the panels.
	HandleID string `oneui:"param"`
	// FirstID is the first panel's id.
	FirstID string `oneui:"param"`
	// SecondID is the second panel's id.
	SecondID string `oneui:"param"`
	// WithHandle draws a grip on the handle.
	WithHandle bool `oneui:"param"`
	// Width and Height are CSS lengths; empty fills the container.
	Width string `oneui:"param"`
	// Height is a CSS length.
	Height string `oneui:"param"`

	dragging bool
}

func (r *Resizable) size() float64 {
	if r.share != nil {
		return *r.share
	}
	if r.Size <= 0 {
		return 50
	}
	return r.Size
}

func (r *Resizable) max() float64 {
	if r.Max <= 0 {
		return 100
	}
	return r.Max
}

func (r *Resizable) set(v float64) {
	v = math.Max(r.Min, math.Min(v, r.max()))
	if v == r.size() {
		return
	}
	r.share = &v
	r.InvalidateAll()
	if r.OnResize != nil {
		r.OnResize(v)
	}
}

// classes is the group's class list.
func (r *Resizable) classes() string {
	if r.Orientation == Vertical {
		return "group column"
	}
	return "group"
}

// handleClasses is the handle's class list.
func (r *Resizable) handleClasses() string {
	if r.Orientation == Vertical {
		return "handle vertical"
	}
	return "handle"
}

// orientation is the handle's aria-orientation: the line it draws.
func (r *Resizable) orientation() string {
	if r.Orientation == Vertical {
		return "horizontal"
	}
	return "vertical"
}

// now is aria-valuenow; Basis the first panel's flex basis.
func (r *Resizable) now() string   { return num(math.Round(r.size()*10) / 10) }
func (r *Resizable) basis() string { return num(r.size()) + "%" }

func (r *Resizable) key(e *oneui.Event) {
	less, more := "ArrowLeft", "ArrowRight"
	if r.Orientation == Vertical {
		less, more = "ArrowUp", "ArrowDown"
	}
	switch e.Key {
	case less:
		r.set(r.size() - 5)
	case more:
		r.set(r.size() + 5)
	case "Home":
		r.set(r.Min)
	case "End":
		r.set(r.max())
	default:
		return
	}
	e.PreventDefault()
}

func (r *Resizable) down(e *oneui.Event) {
	e.PreventDefault()
	setState(&r.Base, &r.dragging, true)
	_ = r.Handle.Focus()
}

func (r *Resizable) move(e *oneui.Event) {
	if !r.dragging {
		return
	}
	if e.Buttons&1 == 0 {
		setState(&r.Base, &r.dragging, false)
		return
	}
	box, ok, err := r.Root.Rect()
	if err != nil || !ok || box.W <= 0 || box.H <= 0 {
		return
	}
	if r.Orientation == Vertical {
		r.set((e.ClientY - box.Y) / box.H * 100)
	} else {
		r.set((e.ClientX - box.X) / box.W * 100)
	}
}

func (r *Resizable) up() { setState(&r.Base, &r.dragging, false) }

// low is the handle's aria-valuemin.
func (r *Resizable) low() string { return num(r.Min) }

// high is the handle's aria-valuemax.
func (r *Resizable) high() string { return num(r.max()) }

func (r *Resizable) isDragging() bool { return r.dragging }
