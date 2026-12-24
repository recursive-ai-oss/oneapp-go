package oneapp

import (
	"context"
	"runtime"

	"recursiveai.org/go/oneplatform/event"
)

// whileModal runs f, a call that waits for a dialog of the system's, and keeps
// the windows alive meanwhile: they are resized and redrawn and answer the
// window system, but take no input. Posted functions and timers wait. Call it
// on the UI goroutine.
func (a *App) whileModal(ctx context.Context, f func()) {
	// AppKit's dialogs belong to this thread and run a loop of their own.
	if runtime.GOOS == "darwin" || a.plat == nil {
		f()
		return
	}
	done := make(chan struct{})
	go func() {
		defer a.plat.Wake()
		defer close(done)
		f()
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		if err := a.plat.Wait(ctx); err != nil {
			<-done
			return
		}
		for {
			ev, ok := a.plat.Next()
			if !ok {
				break
			}
			if passesModal(ev) {
				a.route(ev)
			} else if m, ok := ev.(event.MenuChosen); ok {
				// A menu bar choice waits for the dialog to close.
				a.Post(func() { a.route(m) })
			}
		}
		a.frames()
	}
}

// passesModal reports whether an event says how things are, not what the
// person did to the window behind the dialog.
func passesModal(ev event.Event) bool {
	switch ev.(type) {
	case event.Resize, event.Move, event.ScaleChanged, event.StateChanged, event.Focus, event.SurfaceLost,
		event.SurfaceCreated, event.AppearanceChanged, event.InsetsChanged, event.DisplaysChanged, event.Lifecycle,
		event.QuitRequested, event.MenuHostChanged, event.ContextMenuClosed:
		return true
	}
	return false
}
