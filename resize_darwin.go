package oneapp

import "recursiveai.org/go/oneplatform/event"

// drawWhileResizing draws each step of a resize by the window's edge: macOS
// tracks such a drag in its own event loop, so the app's loop does not turn
// until the button is released.
func (w *Window) drawWhileResizing() {
	w.plat.SetResizeHandler(func(event.Resize) {
		if w.closed {
			return
		}
		w.invalid = true
		w.tick(w.app.nowMS())
		w.frame()
	})
}
