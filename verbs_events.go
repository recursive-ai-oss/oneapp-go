package oneapp

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/onerender"
)

// keyLocation is KeyboardEvent.location for a physical key code (UI Events
// section 3.7.3: 1 left, 2 right, 3 numeric keypad).
func keyLocation(code string) int {
	switch code {
	case "ShiftLeft", "ControlLeft", "AltLeft", "MetaLeft":
		return 1
	case "ShiftRight", "ControlRight", "AltRight", "MetaRight":
		return 2
	}
	if strings.HasPrefix(code, "Numpad") || strings.HasPrefix(code, "Keypad") {
		return 3
	}
	return 0
}

// holdModifiers presses the modifier keys named in chord ("Ctrl+Shift") and
// returns the function that releases them.
func (w *Window) holdModifiers(chord string) (release func(), err error) {
	var held []keys.Key
	release = func() {
		for i := len(held) - 1; i >= 0; i-- {
			w.injector().Key(w.plat, held[i], false)
		}
		w.app.settle()
	}
	if chord == "" {
		return func() {}, nil
	}
	for _, name := range strings.Split(chord, "+") {
		var k keys.Key
		switch strings.ToLower(name) {
		case "ctrl", "control":
			k = keys.KeyLeftControl
		case "shift":
			k = keys.KeyLeftShift
		case "alt":
			k = keys.KeyLeftAlt
		case "meta", "super", "cmd":
			k = keys.KeyLeftMeta
		default:
			release()
			return nil, vErr(codeInvalid, "modifiers are Shift, Ctrl, Alt and Meta")
		}
		w.injector().Key(w.plat, k, true)
		held = append(held, k)
	}
	w.app.settle()
	return release, nil
}

// setShown raises the page's visibility and page events for the window being
// hidden or shown (HTML, "page visibility"; pagehide and pageshow).
func (w *Window) setShown(visible bool) error {
	if w.hidden == !visible {
		return nil
	}
	if !w.app.cfg.Headless {
		// CanHide was asked by the caller.
		var err error
		if visible {
			err = w.plat.Show()
		} else {
			err = w.plat.Hide()
		}
		if err != nil {
			return fmt.Errorf("oneapp: show or hide: %w", err)
		}
	}
	w.hidden = !visible
	if !visible {
		w.app.hides++
		w.hiddenAt = w.app.hides
	}
	// A hidden window gives back its page's caches at once; a shown one redraws.
	if visible {
		w.invalid = true
	} else {
		w.trim()
	}
	state, page := "visible", "pageshow"
	if !visible {
		state, page = "hidden", "pagehide"
	}
	w.doc.Dispatch(onerender.NodeDocument, &onerender.Event{Type: "visibilitychange", Bubbles: true, Data: state})
	w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: page})
	return nil
}

// Visible reports whether the window is shown; false after it was hidden.
func (w *Window) Visible() bool { return !w.hidden }

func eventVerbs() []*verb {
	sel := argSpec{"selector", kString, "CSS selector"}
	idx := argSpec{"index", kInt, "the nth match (default 0)"}
	point := []argSpec{sel, idx, {"x", kNum, "CSS px"}, {"y", kNum, "CSS px"}}
	return []*verb{
		{name: "compose", windowed: true, doc: "Shows an input method's uncommitted text in the focused field; with commit, ends the composition.",
			args: []argSpec{{"preedit", kString, "uncommitted text"}, {"commit", kBool, "end the composition"}, {"text", kString, "committed text (default the preedit)"}},
			run: func(c *call) (any, error) {
				w := c.win
				if !isTextFocus(w) {
					return nil, vErr(codeNoFocus, "nothing that takes text has focus; click it first")
				}
				pre, err := c.str("preedit", "")
				if err != nil {
					return nil, err
				}
				commit, err := c.boolean("commit", false)
				if err != nil {
					return nil, err
				}
				if pre != "" {
					n := len(pre)
					w.injector().Composition(w.plat, pre, n, n)
					w.app.settle()
				}
				if commit {
					text, err := c.str("text", pre)
					if err != nil {
						return nil, err
					}
					w.injector().Text(w.plat, text)
					w.app.settle()
				}
				res := map[string]any{}
				if n := w.doc.Ref().Node(w.doc.ActiveElement()); n != nil {
					if v, ok := w.describe(n)["value"]; ok {
						res["value"] = v
					}
				}
				return res, nil
			}},
		{name: "pen", windowed: true, doc: "A pen touches down at an element or point, strokes by dx, dy and lifts.",
			args: append(point[:len(point):len(point)], argSpec{"pressure", kNum, "0 to 1 (default 0.5)"}, argSpec{"dx", kNum, "CSS px"}, argSpec{"dy", kNum, "CSS px"}),
			run: func(c *call) (any, error) {
				w := c.win
				p, err := c.num("pressure", 0.5)
				if err != nil || p < 0 || p > 1 {
					return nil, vErr(codeInvalid, "pressure is 0 to 1")
				}
				dx, _ := c.num("dx", 0)
				dy, _ := c.num("dy", 0)
				x, y, el, err := c.target()
				if err != nil {
					return nil, err
				}
				b := w.before()
				j := w.injector()
				x1, y1 := float32(x+dx), float32(y+dy)
				j.TouchWith(w.plat, event.TouchDown, 1, float32(x), float32(y), float32(p), event.PointerPen)
				if dx != 0 || dy != 0 {
					j.TouchWith(w.plat, event.TouchMove, 1, x1, y1, float32(p), event.PointerPen)
				}
				j.TouchWith(w.plat, event.TouchUp, 1, x1, y1, 0, event.PointerPen)
				w.app.settle()
				return map[string]any{"at": map[string]float64{"x": x, "y": y}, "effect": w.effect(b, el, false)}, nil
			}},
		{name: "drag", windowed: true, doc: "Presses the left button at the start, moves in steps, releases at the end.",
			args: []argSpec{sel, idx, {"x", kNum, "CSS px"}, {"y", kNum, "CSS px"}, {"toSelector", kString, "end element"}, {"toIndex", kInt, ""}, {"toX", kNum, "CSS px"}, {"toY", kNum, "CSS px"}, {"steps", kInt, "default 8"}},
			run:  func(c *call) (any, error) { return c.dragVerb() }},
		windowStateVerb(), displaysVerb(), lifecycleVerb(), autostartVerb(), permissionVerb(), exportVerb(),
		taskbarVerb(),
		elementVerb(),
		mediaVerb(),
		osDropVerb(),
		osDragOutVerb(),
		{name: "memory", doc: "What the process holds.", args: []argSpec{{"collect", kBool, "run a full collection first"}},
			run: func(c *call) (any, error) {
				collect, err := c.boolean("collect", false)
				if err != nil {
					return nil, err
				}
				if collect {
					debug.FreeOSMemory()
				}
				var m runtime.MemStats
				runtime.ReadMemStats(&m)
				res := map[string]any{"pid": os.Getpid(), "rssBytes": m.Sys - m.HeapReleased, "managed": map[string]any{
					"heapBytes": m.HeapAlloc, "committedBytes": m.HeapSys - m.HeapReleased, "fragmentedBytes": m.HeapInuse - m.HeapAlloc,
					"allocatedBytes": m.TotalAlloc, "gen0": m.NumGC, "gen1": 0, "gen2": m.NumForcedGC,
				}}
				procMemory(res)
				return res, nil
			}},
		{name: "document_open", doc: "Delivers a file as if the system had opened it with the app.", args: []argSpec{{"path", kString, "a path or file: address"}},
			run: func(c *call) (any, error) {
				p, err := c.str("path", "")
				if err != nil || p == "" {
					return nil, vErr(codeInvalid, "document_open needs a path")
				}
				return map[string]any{"posted": c.app.openDocument(strings.TrimPrefix(p, "file://"))}, nil
			}},
	}
}

// procMemory fills the resident sizes from /proc where the system has it
// (proc_pid_statm(5): size, resident, shared pages).
func procMemory(res map[string]any) {
	data, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return
	}
	f := strings.Fields(string(data))
	if len(f) < 3 {
		return
	}
	rss, err1 := strconv.ParseInt(f[1], 10, 64)
	shared, err2 := strconv.ParseInt(f[2], 10, 64)
	if err1 != nil || err2 != nil {
		return
	}
	page := int64(os.Getpagesize())
	res["rssBytes"], res["anonBytes"], res["fileBytes"] = rss*page, (rss-shared)*page, shared*page
}

// openDocument hands an existing file to the app's document handler and
// activation listeners.
func (a *App) openDocument(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || (a.onActivate.Len() == 0 && a.cfg.OnDocument == nil) {
		return false
	}
	act := documentActivation(path)
	a.Post(func() {
		a.openDocuments(act.Args)
		for f := range a.onActivate.All() {
			f(act)
		}
	})
	return true
}

func (c *call) dragVerb() (any, error) {
	w := c.win
	steps, err := c.intv("steps", 8)
	if err != nil || steps < 1 || steps > 1000 {
		return nil, vErr(codeInvalid, "steps must be 1 to 1000")
	}
	// A selector end is just inside the element's left edge (start) or right
	// edge (end) at half its height.
	edge := func(selArg, idxArg, xArg, yArg string, right bool) (float64, float64, error) {
		if !c.has(selArg) {
			if !c.has(xArg) || !c.has(yArg) {
				return 0, 0, vErr(codeInvalid, "give %s, or %s and %s", selArg, xArg, yArg)
			}
			x, err := c.num(xArg, 0)
			if err != nil {
				return 0, 0, err
			}
			y, err := c.num(yArg, 0)
			return x, y, err
		}
		s, err := c.str(selArg, "")
		if err != nil {
			return 0, 0, err
		}
		i, err := c.intv(idxArg, 0)
		if err != nil {
			return 0, 0, err
		}
		n, err := w.find(s, i)
		if err != nil {
			return 0, 0, err
		}
		r, ok := w.doc.BoundingClientRect(n.ID())
		if !ok || r.W <= 0 || r.H <= 0 {
			return 0, 0, vErr(codeNotVisible, "%s has no box", s)
		}
		x := r.X + min(2, r.W/2)
		if right {
			x = r.X + r.W - min(2, r.W/2)
		}
		return x, r.Y + r.H/2, nil
	}
	x, y, err := edge("selector", "index", "x", "y", false)
	if err != nil {
		return nil, err
	}
	tx, ty, err := edge("toSelector", "toIndex", "toX", "toY", true)
	if err != nil {
		return nil, err
	}
	j := w.injector()
	j.PointerMove(w.plat, float32(x), float32(y))
	w.app.settle()
	j.PointerButton(w.plat, event.ButtonLeft, true)
	w.app.settle()
	for i := 1; i <= steps; i++ {
		f := float64(i) / float64(steps)
		j.PointerMove(w.plat, float32(x+(tx-x)*f), float32(y+(ty-y)*f))
		w.app.settle()
	}
	j.PointerButton(w.plat, event.ButtonLeft, false)
	w.app.settle()
	return map[string]any{"from": map[string]float64{"x": x, "y": y}, "to": map[string]float64{"x": tx, "y": ty}, "selectedText": w.doc.Page().SelectedText()}, nil
}

func documentActivation(path string) shell.Activation {
	return shell.Activation{Kind: shell.OpenRequest, Args: []string{path}, URIs: []string{(&url.URL{Scheme: "file", Path: filepath.ToSlash(path)}).String()}}
}
