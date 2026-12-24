package oneapp

import (
	"context"

	"recursiveai.org/go/oneplatform/shell"
)

// The menu item IDs the app answers itself in a tray menu made with ShowTray.
const (
	// TrayItemShow shows the main window (see App.ShowMainWindow).
	TrayItemShow = "oneapp.show"
	// TrayItemQuit quits the app (see App.Quit).
	TrayItemQuit = "oneapp.quit"
)

// ShowMainWindow brings the main window to the front: it restores and
// activates the window when one is open, and opens a new one from the app's
// Root (or HTML) when every window has been closed, which is how a tray app
// shows itself again. Call it on the UI goroutine (from a handler, a posted
// function or OnActivation).
//
// A closed window is gone with its page: state a component keeps in its own
// fields starts over, so keep what must survive in the program's own model.
func (a *App) ShowMainWindow() (*Window, error) {
	if a.Closed() {
		return nil, ErrClosed
	}
	if w := a.Main(); w != nil {
		return w, w.Activate("")
	}
	return a.openMain()
}

// ShowTray puts an icon with a menu in the system's tray; an empty ID and
// Title are the app's. onItem, which may be nil, gets the ID of each item
// chosen, on the UI goroutine; the app itself answers [TrayItemShow] and
// [TrayItemQuit]. done, which may be nil, runs on the UI goroutine with the
// icon, or with an error where the desktop has no tray. While there is an icon
// the app keeps running without windows.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) ShowTray(o shell.TrayOptions, onItem func(id string), done func(*shell.Tray, error)) {
	if o.ID == "" {
		o.ID = a.cfg.ID
	}
	if o.Title == "" {
		o.Title = a.cfg.Title
	}
	open := func(ctx context.Context) (*shell.Tray, error) {
		d, err := a.desktopShell(ctx)
		if err != nil {
			return nil, err
		}
		return d.NewTray(ctx, o)
	}
	// The app must not end for want of a window while the tray is on its way.
	a.pendingTrays++
	later(a, a.standShell != nil, open, func(t *shell.Tray, err error) {
		a.pendingTrays--
		if err == nil {
			a.keepTray(t, onItem)
		}
		if done != nil {
			done(t, err)
		}
	})
}

func (a *App) keepTray(t *shell.Tray, onItem func(id string)) {
	a.trays = append(a.trays, t)
	go func() {
		for ev := range t.Events() {
			ev := ev
			if !a.Post(func() { a.trayEvent(ev, onItem) }) {
				return
			}
		}
		// The channel closes with the tray: it no longer keeps the app running.
		a.Post(func() { a.dropTray(t) })
	}()
}

// trayEvent runs on the UI goroutine for each event of a tray made by ShowTray.
func (a *App) trayEvent(ev shell.TrayEvent, onItem func(string)) {
	switch ev.Kind {
	case shell.TrayEventActivate:
		_, _ = a.ShowMainWindow()
	case shell.TrayEventMenuItem:
		switch ev.ItemID {
		case TrayItemShow:
			_, _ = a.ShowMainWindow()
		case TrayItemQuit:
			a.Quit()
		default:
			if onItem != nil {
				onItem(ev.ItemID)
			}
		}
	}
}

func (a *App) dropTray(t *shell.Tray) {
	for i, x := range a.trays {
		if x == t {
			a.trays = append(a.trays[:i], a.trays[i+1:]...)
			return
		}
	}
}
