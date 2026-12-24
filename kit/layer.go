package kit

import (
	"strconv"

	"recursiveai.org/go/oneui"
)

// modelOf returns the *Overlay a component was given as its Model, or the
// one it keeps for itself in own.
func modelOf(model *Overlay, own **Overlay) *Overlay {
	if model != nil {
		return model
	}
	if *own == nil {
		*own = NewOverlay()
	}
	return *own
}

func px(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "px" }

// sideOf and alignOf read the string parameters, falling back to the defaults.
func sideOf(s Side, def Side) Side {
	switch s {
	case SideTop, SideBottom, SideLeft, SideRight:
		return s
	}
	return def
}

func alignOf(s Align, def Align) Align {
	switch s {
	case AlignStart, AlignCenter, AlignEnd:
		return s
	}
	return def
}

// placeLayer positions an absolutely placed layer against its anchor once the
// layer has a box: it measures both and the viewport, runs [resolve], and
// writes the result as left and top offsets from the anchor. The layer gets
// the class "placed" and data-side naming the side it ended on, and is shown
// (layers start hidden so they do not flash at their unplaced position).
// With clampMain the layer is also pulled inside the window along its own axis.
// A host that answers no layout queries leaves the layer at its CSS position.
func placeLayer(ctx *oneui.Context, anchor, layer *oneui.ElementRef, side Side, align Align, offset float64, clampMain ...bool) {
	n := layer.Node()
	if n == 0 {
		return
	}
	defer ctx.SetStyle(n, "visibility", "visible")
	a, aok, err := anchor.Rect()
	if err != nil || !aok {
		return
	}
	l, lok, err := layer.Rect()
	if err != nil || !lok {
		return
	}
	vp, err := ctx.ViewportSize()
	if err != nil {
		return
	}
	p := resolve(box{a.X, a.Y, a.W, a.H}, l.W, l.H, box{0, 0, vp.W, vp.H}, side, align, offset)
	if len(clampMain) > 0 && clampMain[0] {
		// A list that fits neither side stays inside the window anyway.
		if p.Side == SideTop || p.Side == SideBottom {
			p.Y = clamp(p.Y, collisionPadding, vp.H-collisionPadding-l.H)
		}
	}
	ctx.Batch(func() {
		ctx.SetStyle(n, "margin", "0")
		ctx.SetStyle(n, "left", px(p.X-a.X))
		ctx.SetStyle(n, "top", px(p.Y-a.Y))
		ctx.SetClass(n, "placed", true)
		ctx.SetAttribute(n, "data-side", string(p.Side))
	})
}
