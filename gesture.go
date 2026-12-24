package oneapp

// Touchpad gestures, which change the page zoom.

import (
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
)

// zoomTo sets the zoom a gesture asks for, kept within the zoom's range.
func (w *Window) zoomTo(z float64) {
	if z > 0 {
		_ = w.SetZoom(clampZoom(z))
	}
}

// pinch zooms with a touchpad pinch, relative to the zoom the gesture began
// at; a cancelled gesture restores it.
func (w *Window) pinch(e event.Pinch) {
	if e.Phase == event.GestureBegin || w.pinchFrom == 0 {
		w.pinchFrom = w.Zoom()
	}
	switch e.Phase {
	case event.GestureCancel:
		w.zoomTo(w.pinchFrom)
	default:
		w.zoomTo(w.pinchFrom * float64(e.Scale))
	}
	if e.Phase == event.GestureEnd || e.Phase == event.GestureCancel {
		w.pinchFrom = 0
	}
}

// smartMagnify doubles the zoom, and the next one returns to where it was.
func (w *Window) smartMagnify() {
	if w.unmagnified != 0 {
		w.zoomTo(w.unmagnified)
		w.unmagnified = 0
		return
	}
	w.unmagnified = w.Zoom()
	w.zoomTo(2 * w.unmagnified)
}

func gestureVerbs() []*verb {
	return []*verb{
		{name: "touchpad", windowed: true, doc: "A touchpad gesture at an element or point: pinch or smartMagnify.",
			args: []argSpec{{"selector", kString, "CSS selector"}, {"index", kInt, "the nth match"}, {"x", kNum, ""}, {"y", kNum, ""},
				{"gesture", kString, "pinch or smartMagnify"}, {"scale", kNum, "of a pinch (2)"}, {"cancel", kBool, "the system cancels it"}, {"durationMs", kInt, "300"}},
			run: func(c *call) (any, error) {
				w := c.win
				g, err := c.str("gesture", "")
				if err != nil || (g != "pinch" && g != "smartMagnify") {
					return nil, vErr(codeInvalid, "gesture must be pinch or smartMagnify")
				}
				scale, err := c.num("scale", 2)
				if err != nil || !(scale > 0 && scale <= 100) {
					return nil, vErr(codeInvalid, "scale must be more than 0, at most 100")
				}
				cancel, err := c.boolean("cancel", false)
				if err != nil {
					return nil, err
				}
				x, y, el, err := c.target()
				if err != nil {
					return nil, err
				}
				b, before := w.before(), w.Zoom()
				j := w.injector()
				j.PointerMove(w.plat, float32(x), float32(y))
				c.app.settle()
				if g == "smartMagnify" {
					j.SmartMagnify(w.plat)
				} else {
					j.Pinch(w.plat, event.GestureBegin, 1)
					const steps = 4
					for i := 1; i <= steps; i++ {
						j.Pinch(w.plat, event.GestureUpdate, float32(1+(scale-1)*float64(i)/steps))
						c.app.settle()
					}
					end := event.GestureEnd
					if cancel {
						end = event.GestureCancel
					}
					j.Pinch(w.plat, end, float32(scale))
				}
				c.app.settle()
				return map[string]any{"at": map[string]float64{"x": x, "y": y}, "zoomBefore": before, "zoomAfter": w.Zoom(), "effect": w.effect(b, el, false)}, nil
			}},
		{name: "pinch", windowed: true, doc: "Two fingers either side of an element or point moved apart or together: the page gets their touches, and the pinch gesture they make zooms.",
			args: []argSpec{{"selector", kString, "CSS selector"}, {"index", kInt, "the nth match"}, {"x", kNum, ""}, {"y", kNum, ""},
				{"startDistance", kNum, "CSS px between the fingers (100)"}, {"endDistance", kNum, "200"}, {"durationMs", kInt, "300"}},
			run: func(c *call) (any, error) {
				w := c.win
				from, err := c.num("startDistance", 100)
				if err != nil || !(from > 0 && from <= 1e5) {
					return nil, vErr(codeInvalid, "startDistance must be more than 0")
				}
				to, err := c.num("endDistance", 200)
				if err != nil || !(to > 0 && to <= 1e5) {
					return nil, vErr(codeInvalid, "endDistance must be more than 0")
				}
				x, y, el, err := c.target()
				if err != nil {
					return nil, err
				}
				b, before := w.before(), w.Zoom()
				j := w.injector()
				fingers := func(put func(*oneplatform.Window, int, float32, float32), apart float64) {
					put(w.plat, 1, float32(x-apart/2), float32(y))
					put(w.plat, 2, float32(x+apart/2), float32(y))
					c.app.settle()
				}
				fingers(j.TouchDown, from)
				fingers(j.TouchMove, (from+to)/2)
				fingers(j.TouchMove, to)
				fingers(j.TouchUp, to)
				j.PointerMove(w.plat, float32(x), float32(y))
				j.Pinch(w.plat, event.GestureBegin, 1)
				j.Pinch(w.plat, event.GestureEnd, float32(to/from))
				c.app.settle()
				return map[string]any{"at": map[string]float64{"x": x, "y": y}, "zoomBefore": before, "zoomAfter": w.Zoom(), "effect": w.effect(b, el, false)}, nil
			}},
	}
}
