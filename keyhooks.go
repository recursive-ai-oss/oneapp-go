package oneapp

import (
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/onerender"
)

// KeyStroke is a key going down or up, with the values the page sees as
// KeyboardEvent.key and code.
type KeyStroke struct {
	// Key and Code are KeyboardEvent.key and KeyboardEvent.code.
	Key, Code string
	// Ctrl, Shift, Alt and Meta report the modifiers held.
	Ctrl, Shift, Alt, Meta bool
	// Repeat reports a key held down, and Down a press rather than a release.
	Repeat, Down bool
}

// WithKeyPreview calls fn before the page sees a key. A true return takes the
// key: the page gets neither it nor the text it would type.
func WithKeyPreview(fn func(*Window, KeyStroke) bool) WindowOption {
	return windowOption(func(c *config) { c.windows.keyPreview = fn })
}

// WithUnhandledKeys calls fn for every key whose event the page did not
// cancel, whatever has focus.
func WithUnhandledKeys(fn func(*Window, KeyStroke)) WindowOption {
	return windowOption(func(c *config) { c.windows.keyRest = fn })
}

func strokeOf(in onerender.KeyInput, down bool) KeyStroke {
	m := in.Modifiers
	return KeyStroke{Key: in.Key, Code: in.Code, Ctrl: m&onerender.ModControl != 0, Shift: m&onerender.ModShift != 0,
		Alt: m&onerender.ModAlt != 0, Meta: m&onerender.ModMeta != 0, Repeat: in.Repeat, Down: down}
}

// previewKey asks the preview hook about e, and remembers a taken key so that
// its text is dropped too.
func (w *Window) previewKey(in onerender.KeyInput, e event.Key) bool {
	w.takenText = false
	fn := w.spec.windows.keyPreview
	if fn == nil {
		return false
	}
	taken := false
	w.app.guard(FaultEventHandler, func() { taken = fn(w, strokeOf(in, e.Down)) })
	w.takenText = taken && e.Down
	return taken
}

// pageKey gives the page a key and reports it when the page let it pass.
func (w *Window) pageKey(in onerender.KeyInput, down bool) {
	w.disp.lastEvent = nil
	// Asked before the key, which may use up the field's history.
	if down && w.history != nil {
		w.text.fieldUndo, w.text.fieldRedo = w.fieldHistory()
	}
	w.doc.Key(in, down)
	fn := w.spec.windows.keyRest
	if fn == nil || (w.disp.lastEvent != nil && w.disp.lastEvent.DefaultPrevented) {
		return
	}
	w.app.guard(FaultEventHandler, func() { fn(w, strokeOf(in, down)) })
}
