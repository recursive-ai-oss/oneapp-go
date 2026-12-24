package oneapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/internal/harness"
)

// verbError is a failed verb: its code is one of the harness's error codes.
type verbError struct{ code, msg string }

func (e *verbError) Error() string { return e.code + ": " + e.msg }

func vErr(code, format string, a ...any) error { return &verbError{code, fmt.Sprintf(format, a...)} }

// Error codes of the harness (see the verbs' documentation).
const (
	codeInvalid     = "invalid_argument"
	codeNoMatch     = "no_match"
	codeNotVisible  = "not_visible"
	codeObscured    = "obscured"
	codeNoFocus     = "no_focus"
	codeTimeout     = "timeout"
	codeUnavailable = "unavailable"
	codeNoWindow    = "no_window"
	codeInternal    = "internal_error"
)

// argument kinds
const (
	kString = "string"
	kInt    = "integer"
	kNum    = "number"
	kBool   = "boolean"
	kArr    = "array"
	kObj    = "object"
	kAny    = ""
)

type argSpec struct {
	name, kind, doc string
}

// call is one verb invocation: its decoded arguments and the window it acts on.
type call struct {
	app  *App
	args map[string]json.RawMessage
	win  *Window
}

type verb struct {
	name, doc string
	args      []argSpec
	// windowed verbs take an optional "window" argument and run with c.win set.
	windowed bool
	// async verbs run on the connection's goroutine (they wait for the app);
	// the others run on the UI goroutine.
	async bool
	run   func(c *call) (any, error)
}

func (c *call) has(name string) bool { _, ok := c.args[name]; return ok }

func (c *call) str(name, def string) (string, error) {
	r, ok := c.args[name]
	if !ok || string(r) == "null" {
		return def, nil
	}
	var s string
	if err := json.Unmarshal(r, &s); err != nil {
		// A window is named by the id the windows verb lists: a number.
		var n json.Number
		if name == "window" && json.Unmarshal(r, &n) == nil {
			return n.String(), nil
		}
		return "", vErr(codeInvalid, "argument %q must be a string", name)
	}
	return s, nil
}

func (c *call) intv(name string, def int) (int, error) {
	r, ok := c.args[name]
	if !ok || string(r) == "null" {
		return def, nil
	}
	var f float64
	if err := json.Unmarshal(r, &f); err != nil || f != float64(int64(f)) {
		return 0, vErr(codeInvalid, "argument %q must be an integer", name)
	}
	return int(f), nil
}

func (c *call) num(name string, def float64) (float64, error) {
	r, ok := c.args[name]
	if !ok || string(r) == "null" {
		return def, nil
	}
	var f float64
	if err := json.Unmarshal(r, &f); err != nil {
		return 0, vErr(codeInvalid, "argument %q must be a number", name)
	}
	return f, nil
}

func (c *call) boolean(name string, def bool) (bool, error) {
	r, ok := c.args[name]
	if !ok || string(r) == "null" {
		return def, nil
	}
	var b bool
	if err := json.Unmarshal(r, &b); err != nil {
		return false, vErr(codeInvalid, "argument %q must be true or false", name)
	}
	return b, nil
}

func (c *call) strs(name string) ([]string, error) {
	r, ok := c.args[name]
	if !ok {
		return nil, nil
	}
	var s []string
	if err := json.Unmarshal(r, &s); err != nil {
		return nil, vErr(codeInvalid, "argument %q must be an array of strings", name)
	}
	return s, nil
}

// handler implements harness.Handler over the app's verb table.
type handler struct {
	a     *App
	verbs map[string]*verb
	order []string
}

func (a *App) newHandler() *handler {
	h := &handler{a: a, verbs: map[string]*verb{}}
	for _, v := range allVerbs() {
		if v.windowed {
			v.args = append(v.args, argSpec{"window", kAny, "a window id from windows, main (the default) or focused"})
		}
		h.verbs[v.name] = v
		h.order = append(h.order, v.name)
	}
	return h
}

func schemaOf(v *verb) json.RawMessage {
	props := map[string]any{}
	for _, a := range v.args {
		p := map[string]any{"description": a.doc}
		if a.kind != "" {
			p["type"] = a.kind
		}
		props[a.name] = p
	}
	b, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "additionalProperties": false})
	return b
}

// Tools implements harness.Handler.
func (h *handler) Tools() []harness.Tool {
	out := make([]harness.Tool, 0, len(h.order))
	for _, n := range h.order {
		v := h.verbs[n]
		out = append(out, harness.Tool{Name: v.name, Description: v.doc, InputSchema: schemaOf(v)})
	}
	return out
}

func errResult(e error) harness.Result {
	code, msg := codeInternal, e.Error()
	if ve, ok := e.(*verbError); ok {
		code, msg = ve.code, ve.msg
	}
	b, _ := json.Marshal(map[string]any{"error": map[string]any{"code": code, "message": msg}})
	return harness.Result{Text: string(b), IsError: true}
}

// Call implements harness.Handler.
func (h *handler) Call(name string, raw json.RawMessage) (res harness.Result) {
	v, ok := h.verbs[name]
	if !ok {
		return errResult(vErr(codeInvalid, "unknown verb %q", name))
	}
	args := map[string]json.RawMessage{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &args); err != nil {
			return errResult(vErr(codeInvalid, "arguments must be a JSON object: %v", err))
		}
	}
	known := map[string]bool{}
	var names []string
	for _, a := range v.args {
		known[a.name] = true
		names = append(names, a.name)
	}
	var unknown []string
	for k := range args {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return errResult(vErr(codeInvalid, "%s: unknown argument %s; it takes %s", name, strings.Join(unknown, ", "), orNone(names)))
	}
	c := &call{app: h.a, args: args}
	var result any
	var err error
	body := func() {
		defer func() {
			if r := recover(); r != nil {
				// A verb that panics is an internal error of the app; report it to the client.
				err = vErr(codeInternal, "%s failed: %v", name, r)
			}
		}()
		if v.windowed {
			var w *Window
			sel, e := c.str("window", "")
			if e == nil && c.has("window") {
				var n int
				if json.Unmarshal(args["window"], &n) == nil {
					sel = strconv.Itoa(n)
				}
			}
			if e != nil {
				err = e
				return
			}
			if !v.async {
				w, err = h.a.pickWindow(sel)
			} else if e := h.a.Do(context.Background(), func() { w, err = h.a.pickWindow(sel) }); e != nil {
				// Asked on the UI goroutine, which opens the first window before it
				// serves anyone: a client that connects early does not miss it.
				err = vErr(codeUnavailable, "the app has ended")
			}
			if err != nil {
				return
			}
			c.win = w
		}
		result, err = v.run(c)
	}
	if v.async {
		body()
	} else if e := h.a.Do(context.Background(), body); e != nil {
		return errResult(vErr(codeUnavailable, "the app has ended"))
	}
	if err != nil {
		return errResult(err)
	}
	if ir, ok := result.(imageResult); ok {
		b, _ := json.Marshal(ir.meta)
		return harness.Result{Text: string(b), Image: ir.png}
	}
	if qr, ok := result.(afterResult); ok {
		b, _ := json.Marshal(qr.v)
		return harness.Result{Text: string(b), After: qr.after}
	}
	b, e := json.Marshal(result)
	if e != nil {
		return errResult(vErr(codeInternal, "%v", e))
	}
	return harness.Result{Text: string(b)}
}

type imageResult struct {
	meta any
	png  []byte
}

type afterResult struct {
	v     any
	after func()
}

func orNone(n []string) string {
	if len(n) == 0 {
		return "no arguments"
	}
	return strings.Join(n, ", ")
}

// pickWindow resolves a "window" argument: "", "main", "focused" or an id.
func (a *App) pickWindow(sel string) (*Window, error) {
	switch sel {
	case "", "main":
		if w := a.Main(); w != nil {
			return w, nil
		}
		for _, w := range a.windows {
			if !w.closed {
				return w, nil
			}
		}
		return nil, vErr(codeNoWindow, "the app has no window")
	case "focused":
		// An open popup holds the keyboard (xdg-shell popup grab).
		for i := len(a.windows) - 1; i >= 0; i-- {
			if w := a.windows[i]; !w.closed && w.role == RolePopup {
				return w, nil
			}
		}
		for _, w := range a.windows {
			if !w.closed && w.plat.Focused() {
				return w, nil
			}
		}
		return a.pickWindow("main")
	}
	for _, w := range a.windows {
		if w.id == sel || strings.TrimPrefix(w.id, "w") == sel {
			if w.closed {
				break
			}
			return w, nil
		}
	}
	return nil, vErr(codeNoWindow, "no window %q; the ids are in the windows verb", sel)
}

// startHarness opens the listener when the app asked for one by option or
// environment. A listener that cannot start stops the app with a message: an
// app started to be driven must not run undriveable.
func (a *App) startHarness() error {
	addr := a.cfg.Harness
	if addr == "" {
		addr = os.Getenv("ONEAPP_HARNESS")
	}
	if addr == "" || addr == "0" || addr == "off" {
		return nil
	}
	if !harness.Enabled {
		return nil // a build without the debug tag has no listener and says nothing
	}
	srv, err := harness.Listen(harness.Config{Address: addr, Version: "0.1.0"}, a.newHandler())
	if err != nil {
		return err
	}
	a.srv = srv
	return nil
}

// wait helpers for async verbs: poll the UI goroutine.
func (a *App) poll(ctx context.Context, timeout time.Duration, cond func() (bool, any)) (any, bool) {
	deadline := time.Now().Add(timeout)
	var last any
	for {
		var ok bool
		var v any
		if err := a.Do(ctx, func() { ok, v = cond() }); err != nil {
			return last, false
		}
		last = v
		if ok {
			return v, true
		}
		if time.Now().After(deadline) {
			return last, false
		}
		time.Sleep(10 * time.Millisecond)
	}
}
