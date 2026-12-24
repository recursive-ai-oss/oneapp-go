package oneapp

import (
	"context"
	"os"
	"sync"

	"recursiveai.org/go/oneplatform/dbus"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/oneui"
)

var desktopMu sync.Mutex

// Desktop opens the app's connection to the desktop services (tray,
// notifications, file dialogs, shortcuts, screenshots) on first use and hands
// it to done. Requests are attributed to the app's id. The error matches
// shell.ErrUnavailable where the session has no bus. An app with simulated
// services (see [WithDesktopServices]), as a headless app is by default, gets a
// stand-in that needs none and is answered through the harness. The calls of
// what it hands over wait for the system: make them on a goroutine of
// [App.Go].
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Desktop(done func(*shell.Desktop, error)) {
	later(a, a.standShell != nil, a.desktopShell, done)
}

// desktopShell is Desktop for the goroutine that may wait.
func (a *App) desktopShell(ctx context.Context) (*shell.Desktop, error) {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	if a.desktop != nil {
		return a.desktop, nil
	}
	// A dialog that names no parent belongs to the main window.
	opts := []shell.Option{shell.WithPortalApp(portalApp(a.cfg)), shell.WithAppName(a.cfg.Title), shell.WithParent(shell.ParentFunc(func() string {
		if w := a.mainPlatform.Load(); w != nil {
			return w.PortalParent()
		}
		return ""
	}))}
	if a.standShell != nil {
		opts = append(opts, shell.WithStandIn(a.standShell))
	}
	d, err := shell.Open(ctx, opts...)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	closed := a.closed
	a.mu.Unlock()
	if closed {
		d.Close()
		return nil, ErrClosed
	}
	a.desktop = d
	return d, nil
}

// OnWindowsChanged registers fn to run on the UI goroutine whenever a window
// opens or closes.
// The returned function removes it.
func (a *App) OnWindowsChanged(fn func()) (remove func()) {
	return a.onWindows.Add(fn)
}

func (a *App) windowsChanged() {
	for f := range a.onWindows.All() {
		f()
	}
}

// OnActivation registers fn to run on the UI goroutine when a later launch of
// a single-instance app hands its arguments over (see WithSingleInstance).
// The returned function removes it.
func (a *App) OnActivation(fn func(shell.Activation)) (remove func()) {
	return a.onActivate.Add(fn)
}

// WindowOf returns the window whose page the context belongs to, or nil. A
// component finds its window from its own Context.
func WindowOf(ctx *oneui.Context) *Window {
	if ctx == nil {
		return nil
	}
	for _, a := range apps() {
		for _, w := range a.windows {
			if w.ctx == ctx {
				return w
			}
		}
	}
	return nil
}

// App returns the app the window belongs to.
func (w *Window) App() *App { return w.app }

// Activate raises the window and gives it the focus, leaving the minimized
// state first. token is a focus token a launcher passed, or empty.
func (w *Window) Activate(token string) error {
	if w.plat.Minimized() {
		w.plat.Restore()
	}
	return w.plat.Activate(token)
}

// instance is the claim on the single-instance name.
type instance interface {
	Primary() bool
	Events() <-chan shell.Activation
	Close() error
}

// acquireInstance claims the single-instance name when WithSingleInstance is
// set. It reports true when another copy runs: the arguments were handed to it
// and this process should end.
func (a *App) acquireInstance(ctx context.Context) (bool, error) {
	if !a.cfg.Single || a.cfg.Headless {
		return false, nil
	}
	var in instance
	if bus, err := shell.Acquire(ctx, a.cfg.ID, a.launchArgs()); err == nil {
		in = bus
	} else if local, err := shell.AcquireLocal(ctx, a.cfg.ID, a.launchArgs()); err == nil {
		in = local // no session bus: copies meet on a private socket
	} else {
		return false, nil // neither: run as the only copy
	}
	if !in.Primary() {
		in.Close()
		return true, nil
	}
	a.instance = in
	go func() {
		for act := range in.Events() {
			act := act
			if !a.Post(func() { a.activated(act) }) {
				return
			}
		}
	}()
	return false, nil
}

func (a *App) activated(act shell.Activation) {
	a.activations++
	a.deliverArgs(act.Args)
	a.deliverToast(act.Args)
	if !a.cfg.NoActivate {
		if w := a.Main(); w != nil {
			if err := w.Activate(act.ActivationToken); err != nil {
				a.activationFailed(err)
			}
		} else if a.cfg.KeepAlive || len(a.trays) > 0 {
			// A tray app with no window: a second launch shows it again.
			if _, err := a.openMain(); err != nil {
				a.activationFailed(err)
			}
		}
	}
	a.openDocuments(act.Args)
	for f := range a.onActivate.All() {
		f(act)
	}
}

// OnActivationFailed registers fn to run on the UI goroutine when a second
// launch could not bring this copy's window to the front, such as on a Wayland
// compositor without xdg_activation_v1. The [App.OnActivation] functions
// still run after it.
// The returned function removes it.
func (a *App) OnActivationFailed(fn func(error)) (remove func()) {
	return a.onActivateErr.Add(fn)
}

func (a *App) activationFailed(err error) {
	a.activationFailures++
	a.activationErr = err
	for fn := range a.onActivateErr.All() {
		a.guard(FaultEventHandler, func() { fn(err) })
	}
}

func (a *App) launchArgs() []string {
	if a.cfg.OnDocument == nil {
		return os.Args[1:]
	}
	return handoverArgs(os.Args[1:])
}

var (
	liveMu   sync.Mutex
	liveApps []*App
)

func register(a *App) {
	liveMu.Lock()
	liveApps = append(liveApps, a)
	liveMu.Unlock()
}

func unregister(a *App) {
	liveMu.Lock()
	defer liveMu.Unlock()
	for i, x := range liveApps {
		if x == a {
			liveApps = append(liveApps[:i], liveApps[i+1:]...)
			return
		}
	}
}

func apps() []*App {
	liveMu.Lock()
	defer liveMu.Unlock()
	return append([]*App(nil), liveApps...)
}

// portalApp names the app to the portals; a program started from its desktop
// entry is identified by the entry, one started directly declares its id.
func portalApp(c config) dbus.PortalApp {
	return dbus.PortalApp{ID: c.ID, Name: c.Title, CreateDesktopEntry: true}
}
