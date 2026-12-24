package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"sync"
)

// Overlay is the open or closed state of a layered component (Dialog,
// AlertDialog, Popover, DropdownMenu, Tooltip, Select, DatePicker). The app
// owns one, passes it as the component's Model and may open or close it from
// code; the component follows it and reports the user's own changes (a click, a
// key, an outside press) through it as well.
//
// An Overlay is used from the goroutine that owns the oneui context the
// component is mounted in. The zero value is a closed overlay.
type Overlay struct {
	mu   sync.Mutex
	open bool
	subs listen.List[func()]
}

// NewOverlay returns a closed overlay.
func NewOverlay() *Overlay { return &Overlay{} }

// IsOpen reports whether the layer is open.
func (o *Overlay) IsOpen() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.open
}

// Show opens the layer. It does nothing when it is open.
func (o *Overlay) Show() { o.SetOpen(true) }

// Hide closes the layer. It does nothing when it is closed.
func (o *Overlay) Hide() { o.SetOpen(false) }

// Toggle opens a closed layer and closes an open one.
func (o *Overlay) Toggle() { o.SetOpen(!o.IsOpen()) }

// SetOpen sets the state and tells every listener when it changed.
func (o *Overlay) SetOpen(v bool) {
	o.mu.Lock()
	if o.open == v {
		o.mu.Unlock()
		return
	}
	o.open = v
	o.mu.Unlock()
	o.poke()
}

// OnChange calls fn after every change of the state, in the order the
// listeners were added, on the goroutine that made the change. The returned
// function removes the listener; it is safe to call more than once.
func (o *Overlay) OnChange(fn func()) (remove func()) { return o.subs.Add(fn) }

// poke tells the listeners; a model that embeds Overlay also uses it for its
// own state.
func (o *Overlay) poke() {
	for f := range o.subs.All() {
		f()
	}
}

// Side is the edge of the anchor a layer sits on.
type Side string

// The sides of an anchor.
const (
	SideBottom Side = "bottom"
	SideTop    Side = "top"
	SideLeft   Side = "left"
	SideRight  Side = "right"
)

// Align is where a layer lines up along the anchor's edge.
type Align string

// The alignments along an edge.
const (
	AlignStart  Align = "start"
	AlignCenter Align = "center"
	AlignEnd    Align = "end"
)

// box is a rectangle in CSS pixels of the viewport.
type box struct{ X, Y, W, H float64 }

// placement is where [resolve] puts a layer.
type placement struct {
	// Side is the side of the anchor the layer ended on, after any flip.
	Side Side
	// X and Y are the layer's top-left corner in the viewport.
	X, Y float64
}

// collisionPadding is the space kept between a layer and the window's edge.
const collisionPadding = 5

// resolve places a layer of the given size next to anchor. The layer starts on
// the preferred side, flips to the opposite side when the preferred one lacks
// room and the other has more, and is then shifted along the edge to stay
// inside the viewport, keeping [collisionPadding] from each edge. offset is
// the gap between anchor and layer. A layer larger than the viewport is
// pinned to the top or left padding.
func resolve(anchor box, w, h float64, view box, side Side, align Align, offset float64) placement {
	room := func(s Side) float64 {
		switch s {
		case SideTop:
			return anchor.Y - view.Y - collisionPadding
		case SideLeft:
			return anchor.X - view.X - collisionPadding
		case SideRight:
			return view.X + view.W - (anchor.X + anchor.W) - collisionPadding
		}
		return view.Y + view.H - (anchor.Y + anchor.H) - collisionPadding
	}
	need := h + offset
	if side == SideLeft || side == SideRight {
		need = w + offset
	}
	if room(side) < need {
		if opp := opposite(side); room(opp) > room(side) {
			side = opp
		}
	}
	var x, y float64
	switch side {
	case SideTop:
		y = anchor.Y - offset - h
		x = alongX(anchor, w, align)
	case SideBottom:
		y = anchor.Y + anchor.H + offset
		x = alongX(anchor, w, align)
	case SideLeft:
		x = anchor.X - offset - w
		y = alongY(anchor, h, align)
	case SideRight:
		x = anchor.X + anchor.W + offset
		y = alongY(anchor, h, align)
	}
	// Shift along the edge only: the side is already chosen.
	if side == SideTop || side == SideBottom {
		x = clamp(x, view.X+collisionPadding, view.X+view.W-collisionPadding-w)
	} else {
		y = clamp(y, view.Y+collisionPadding, view.Y+view.H-collisionPadding-h)
	}
	return placement{Side: side, X: x, Y: y}
}

func opposite(s Side) Side {
	switch s {
	case SideTop:
		return SideBottom
	case SideBottom:
		return SideTop
	case SideLeft:
		return SideRight
	}
	return SideLeft
}

func alongX(a box, w float64, al Align) float64 {
	switch al {
	case AlignCenter:
		return a.X + (a.W-w)/2
	case AlignEnd:
		return a.X + a.W - w
	}
	return a.X
}

func alongY(a box, h float64, al Align) float64 {
	switch al {
	case AlignCenter:
		return a.Y + (a.H-h)/2
	case AlignEnd:
		return a.Y + a.H - h
	}
	return a.Y
}

// clamp limits v to [lo, hi]; when the range is empty it returns lo, so an
// oversized layer sits at the padding edge.
func clamp(v, lo, hi float64) float64 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
