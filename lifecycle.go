package oneapp

import (
	"fmt"
	"io"
	"os"
	"strings"

	"recursiveai.org/go/oneplatform/event"
)

// LifecycleState is a stage of an app's life that it may want to act on.
type LifecycleState uint8

// The lifecycle states. Desktops send SessionEnding; phones also pause and
// resume.
const (
	Resumed LifecycleState = iota
	Paused
	LowMemory     // drop caches that can be rebuilt
	SessionEnding // the user is logging out or shutting down: save now
)

// String returns "Resumed", "Paused", "LowMemory" or "SessionEnding".
func (s LifecycleState) String() string {
	switch s {
	case Paused:
		return "Paused"
	case LowMemory:
		return "LowMemory"
	case SessionEnding:
		return "SessionEnding"
	}
	return "Resumed"
}

// OnLifecycle registers fn to be called on the UI goroutine at each change.
// Call it before [App.Run] or on the UI goroutine.
// The returned function removes it.
func (a *App) OnLifecycle(fn func(LifecycleState)) (remove func()) {
	return a.onLifecycle.Add(fn)
}

// IsForeground reports false between Paused and Resumed. Call it on the UI
// goroutine.
func (a *App) IsForeground() bool { return !a.paused }

func (a *App) lifecycle(s LifecycleState) {
	switch s {
	case Paused:
		a.paused = true
	case Resumed:
		a.paused = false
	}
	if s == Paused || s == LowMemory {
		for _, w := range a.windows {
			w.trim()
		}
	}
	for fn := range a.onLifecycle.All() {
		a.guard(FaultEventHandler, func() { fn(s) })
	}
}

func platformLifecycle(s event.LifecycleState) LifecycleState {
	switch s {
	case event.Paused:
		return Paused
	case event.LowMemory:
		return LowMemory
	case event.SessionEnding:
		return SessionEnding
	}
	return Resumed
}

func lifecycleVerb() *verb {
	return &verb{name: "lifecycle", doc: "Reads whether the app is in the foreground; with state, raises that lifecycle change.",
		args: []argSpec{{"state", kString, "paused, resumed, low_memory or session_ending"}},
		run: func(c *call) (any, error) {
			if c.has("state") {
				name, err := c.str("state", "")
				if err != nil {
					return nil, err
				}
				s, ok := map[string]LifecycleState{"paused": Paused, "resumed": Resumed, "low_memory": LowMemory, "session_ending": SessionEnding}[name]
				if !ok {
					return nil, vErr(codeInvalid, "unknown state %q", name)
				}
				c.app.lifecycle(s)
			}
			return map[string]any{"foreground": c.app.IsForeground()}, nil
		}}
}

// Trace is a set of the things [WithTrace] can report.
type Trace uint8

// What can be traced.
const (
	TraceInput    Trace = 1 << iota // keys, text, buttons, scrolling and focus
	TraceAutofill                   // what autofill finds and fills
	TraceAll      = TraceInput | TraceAutofill
)

// WithTrace writes a line to standard error for each thing the window takes
// from the system, of the kinds in what. A line never holds typed text. Without
// it the ONEAPP_TRACE variable decides: "input", "autofill" or "all".
func WithTrace(what Trace) Option { return appOption(func(c *config) { c.windows.trace = what }) }

// traces reports whether one kind is traced.
func (a *App) traces(kind Trace, name string) bool {
	if what := a.cfg.windows.trace; what != 0 {
		return what&kind != 0
	}
	what := os.Getenv("ONEAPP_TRACE")
	return what == "all" || strings.Contains(what, name)
}

var traceOut io.Writer = os.Stderr

func (w *Window) traceInput(ev event.Event) {
	if !w.app.traces(TraceInput, "input") {
		return
	}
	switch ev.(type) {
	case event.Key, event.Text, event.Composition, event.PointerButton, event.Scroll, event.Focus:
		// The kind only: keys and text are the person's.
		fmt.Fprintf(traceOut, "oneapp input: window %s: %s\n", w.id, ev.Kind())
	}
}
