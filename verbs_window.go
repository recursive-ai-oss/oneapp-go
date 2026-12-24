package oneapp

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"recursiveai.org/go/oneplatform"
)

// windowStateResult answers window_state. Sizes and places are device pixels.
func (w *Window) windowStateResult() map[string]any {
	sc := w.plat.Scale()
	b, normal := w.Bounds(), w.NormalBounds()
	state := w.State().String()
	if w.Minimized() {
		state = "minimized"
	}
	decoration := "none"
	switch w.plat.Decoration() {
	case oneplatform.FrameServer:
		decoration = "server"
	case oneplatform.FrameClient:
		decoration = "client"
	}
	res := map[string]any{"state": state, "minimized": w.Minimized(), "visible": w.Visible() && !w.Minimized(),
		"focused": w.Focused(), "x": int(b.X), "y": int(b.Y), "width": int(b.Width), "height": int(b.Height), "scale": sc, "decoration": decoration,
		"normal":   winRectJSON(normal),
		"canPlace": w.CanPlace(), "canHide": w.CanHide(),
		"titleBarMoves": w.titleBarMoves, "edgeResizes": w.edgeResizes, "titleBarToggles": w.titleBarToggles}
	if d, ok := w.Display(); ok {
		res["display"] = displayJSON(w.displayIndex(), d)
	}
	return res
}

func winRectJSON(r Rect) map[string]int {
	return map[string]int{"x": int(r.X), "y": int(r.Y), "width": int(r.Width), "height": int(r.Height)}
}

func displayJSON(i int, d Display) map[string]any {
	return map[string]any{"id": strconv.Itoa(i), "name": fmt.Sprintf("display %d", i), "primary": d.Primary, "scale": d.Scale,
		"bounds": winRectJSON(d.Bounds), "workArea": winRectJSON(d.WorkArea)}
}

func displaysVerb() *verb {
	return &verb{name: "displays", doc: "The desktop's screens, rectangles in device pixels.", run: func(c *call) (any, error) {
		list := []any{}
		for i, d := range c.app.Displays() {
			list = append(list, displayJSON(i, d))
		}
		return map[string]any{"displays": list}, nil
	}}
}

// changeWindowState applies the arguments of window_state and returns what the
// window system has to agree to.
func (w *Window) changeWindowState(c *call) (agreed func() bool, err error) {
	var want []func() bool
	w.noteNormal()
	if c.has("visible") {
		v, err := c.boolean("visible", true)
		if err != nil {
			return nil, err
		}
		if !w.CanHide() {
			return nil, vErr(codeUnavailable, "this window cannot be hidden")
		}
		if err := w.setShown(v); err != nil {
			return nil, vErr(codeUnavailable, "%v", err)
		}
	}
	if c.has("state") {
		s, err := c.str("state", "")
		if err != nil {
			return nil, err
		}
		switch s {
		case "maximized":
			w.Maximize()
		case "minimized":
			w.Minimize()
		case "fullscreen":
			w.SetFullscreen(true)
		case "normal":
			if w.Minimized() {
				w.Restore()
			}
			if w.State() != StateNormal {
				w.Restore()
			}
		default:
			return nil, vErr(codeInvalid, "state must be normal, maximized, fullscreen or minimized")
		}
		want = append(want, func() bool {
			if s == "minimized" {
				return w.Minimized()
			}
			return w.State().String() == s
		})
	}
	if c.has("x") || c.has("y") {
		b := w.Bounds()
		x, err := c.num("x", b.X)
		if err != nil {
			return nil, err
		}
		y, err := c.num("y", b.Y)
		if err != nil {
			return nil, err
		}
		if math.Abs(x) > maxWindowCoordinate || math.Abs(y) > maxWindowCoordinate {
			return nil, vErr(codeInvalid, "the place is out of range")
		}
		if err := w.MoveTo(int(math.Round(x)), int(math.Round(y))); err != nil {
			return nil, vErr(codeUnavailable, "%v", err)
		}
	}
	if c.has("width") || c.has("height") {
		pw, ph := w.plat.PixelSize()
		wd, err := c.intv("width", pw)
		if err != nil {
			return nil, err
		}
		ht, err := c.intv("height", ph)
		if err != nil {
			return nil, err
		}
		sc := w.Scale() // the verb takes device pixels
		if err := w.Resize(int(math.Round(float64(wd)/sc)), int(math.Round(float64(ht)/sc))); err != nil {
			return nil, vErr(codeInvalid, "%v", err)
		}
		want = append(want, func() bool { a, b := w.plat.PixelSize(); return a == wd && b == ht })
	}
	if center, err := c.boolean("center", false); err != nil {
		return nil, err
	} else if center {
		if err := w.Center(); err != nil {
			return nil, vErr(codeUnavailable, "%v", err)
		}
	}
	return func() bool {
		for _, f := range want {
			if !f() {
				return false
			}
		}
		return true
	}, nil
}

func windowStateVerb() *verb {
	return &verb{name: "window_state", windowed: true, async: true, doc: "Reads, and with arguments sets, the window's state and place.",
		args: []argSpec{{"state", kString, "normal, maximized, fullscreen or minimized"}, {"x", kNum, "device px"}, {"y", kNum, "device px"},
			{"width", kInt, "device px"}, {"height", kInt, "device px"}, {"visible", kBool, "show or hide"}, {"center", kBool, "centre on the work area"}},
		run: func(c *call) (any, error) {
			w := c.win
			var agreed func() bool
			var cerr error
			if err := c.app.Do(context.Background(), func() { agreed, cerr = w.changeWindowState(c) }); err != nil {
				return nil, err
			}
			if cerr != nil {
				return nil, cerr
			}
			// Up to a second for the window system to agree; then report
			// what it did.
			c.app.poll(context.Background(), time.Second, func() (bool, any) {
				c.app.settle()
				return agreed(), nil
			})
			var res map[string]any
			err := c.app.Do(context.Background(), func() {
				w.checkFullscreen()
				c.app.settle()
				res = w.windowStateResult()
			})
			return res, err
		}}
}

// taskbarVerb reads and sets the taskbar button of a window.
func taskbarVerb() *verb {
	return &verb{name: "taskbar_status", windowed: true, doc: "Reads and sets the taskbar button's progress and badge.",
		args: []argSpec{{"state", kString, "none, indeterminate, normal, error or paused"}, {"fraction", kNum, "0 to 1"}, {"badge", kInt, "0 for none"}},
		run: func(c *call) (any, error) {
			w := c.win
			t := w.taskbar
			s, err := c.str("state", t.Progress.String())
			if err != nil {
				return nil, err
			}
			p := slices.Index(progressNames[:], s)
			if p < 0 {
				return nil, vErr(codeInvalid, "unknown state %q", s)
			}
			fraction, err := c.num("fraction", t.Fraction)
			if err != nil {
				return nil, err
			}
			if c.has("state") || c.has("fraction") {
				if err := w.SetTaskbarProgress(ProgressState(p), fraction); err != nil {
					return nil, vErr(codeInvalid, "%v", err)
				}
			}
			if c.has("badge") {
				badge, err := c.intv("badge", 0)
				if err != nil {
					return nil, err
				}
				if err := w.SetBadgeCount(badge); err != nil {
					return nil, vErr(codeInvalid, "%v", err)
				}
			}
			t = w.taskbar
			return map[string]any{"available": true, "state": t.Progress.String(), "fraction": t.Fraction, "badge": t.Badge}, nil
		}}
}
