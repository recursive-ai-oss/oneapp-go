package oneapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"recursiveai.org/go/oneapp/internal/harness"
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneapp/internal/sysfont"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/dbus"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/shell"
)

// ErrClosed is returned by calls on an app that has ended, ShowMainWindow among
// them.
var ErrClosed = errors.New("oneapp: the app has ended")

var errLoopRunning = errors.New("oneapp: the loop is already running on this goroutine")

// App is a running application: its windows, its event loop and its
// harness. Create one with New and run it with Run, or use the function Run
// for the common case.
//
// Every method of App and Window may be called on the UI goroutine, the one
// that runs the loop, and none of them waits there for the system or the
// person: what can take time takes a completion function, which runs on the UI
// goroutine, may be nil, may be called before the method returns, and is not
// called once the app has ended. Only these are safe from
// other goroutines: [App.Post], [App.Do], [App.Go], [App.Quit],
// [App.DeliverURL], [App.DeliverDocument], [App.NotifyLanguageChanged] and the
// stop function [App.WatchLocation] returns.
// From another goroutine, call a method that takes a completion function
// through [App.Post] and wait on a channel and on [App.Context], as the example
// of [App.OpenURL] does.
type App struct {
	// systemMenus is set where the edit menu is the system's own popup menu.
	systemMenus bool
	display     appDisplay
	displays    []Display // a headless app's screens
	observing   bool
	standIn     desktopState

	onRejected    listen.List[func(*Window, *ChangeRejected)]
	warned        map[string]bool
	onUnavailable listen.List[func(error)]
	paused        bool
	onLifecycle   listen.List[func(LifecycleState)]
	onReopen      listen.List[func(hadVisibleWindow bool)]
	hides         int // numbers each hiding of a window

	onAppearance listen.List[func(SystemAppearance)]
	appearance   SystemAppearance
	cfg          config
	plat         *oneplatform.App
	sched        *scheduler
	pip          *pipState // the floating video, if one is
	start        time.Time

	mu     sync.Mutex
	posts  []func()
	closed bool

	windows       []*Window
	byID          map[event.WindowID]*Window
	nextWin       int
	quit          bool
	inLoop        bool
	started       bool // Start has run
	handedOver    bool
	activationErr error
	onDisplays    listen.List[func()]
	onActivateErr listen.List[func(error)]
	ctx           context.Context
	life          context.Context // ends with the app; given to background work
	endLife       context.CancelFunc
	ui            atomic.Uint64 // the goroutine inside the loop, 0 when none
	secretOrder   serial
	pendingTrays  int // trays asked for and not yet shown

	srv       *harness.Server
	a11y      a11yState
	menuHost  bool       // the harness says a global menu is up (headless)
	a11yWatch *dbus.Conn // the accessibility bus connection, watched for loss

	desktop                         *shell.Desktop
	dialogs                         []*fileDialog
	standShell                      *shell.StandIn // nil when the system's desktop is used
	instance                        instance
	onWindows                       listen.List[func()]
	onActivate                      listen.List[func(shell.Activation)]
	activations, activationFailures int
	reloader                        *reloader
	trays                           []*shell.Tray // made by ShowTray; while any exists the app outlives its windows

	spelling     *speller
	onSpellcheck listen.List[func(SpellcheckStatus)]
	visitedSubs  listen.List[func()]
	notices      notices
	sysFonts     *sysfont.Provider

	mainPlatform atomic.Pointer[oneplatform.Window] // for dialog parents, read off the UI goroutine
	skippedFonts []int
	ext          integration
	fetch        fetches
}

// New creates an app: it connects to the window system (or the headless
// backend) but opens no window until Run.
func New(opts ...Option) (*App, error) {
	var cfg config
	for _, o := range opts {
		o.applyApp(&cfg)
	}
	if cfg.projectErr != nil {
		return nil, cfg.projectErr
	}
	if cfg.ID == "" {
		cfg.ID = filepath.Base(os.Args[0])
	}
	if cfg.Title == "" {
		cfg.Title = cfg.ID
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		cfg.Width, cfg.Height = 960, 720
	}
	if os.Getenv("ONEAPP_BACKEND") == "headless" {
		cfg.Headless = true
	}
	if os.Getenv("ONEAPP_PRESENTER") == "cpu" {
		cfg.Presenter = PresenterCPU
	}
	po := []oneplatform.Option{}
	if cfg.Headless {
		po = append(po, oneplatform.WithBackend(oneplatform.BackendHeadless))
	}
	if cfg.DisplayName != "" {
		po = append(po, oneplatform.WithDisplayName(cfg.DisplayName))
	}
	if cfg.headlessMenus {
		po = append([]oneplatform.Option{oneplatform.WithHeadlessMenus(true)}, po...)
	}
	plat, err := oneplatform.New(po...)
	if err != nil && cfg.DisplayName != "" && !cfg.Headless {
		// The name picks a display when that display exists; where it does not
		// (a Wayland socket name on an X11 session) the environment decides.
		plat, err = oneplatform.New(po[:len(po)-1]...)
	}
	if err != nil {
		return nil, fmt.Errorf("oneapp: %w", err)
	}
	a := &App{cfg: cfg, plat: plat, systemMenus: runtime.GOOS == "windows" || runtime.GOOS == "darwin" && !cfg.Headless || cfg.headlessMenus, sched: &scheduler{}, start: time.Now(), byID: map[event.WindowID]*Window{}}
	a.life, a.endLife = context.WithCancel(context.Background())
	plat.SetMenuLoopHandler(a.turnInMenu)
	if a.simulatedServices() {
		a.standShell = shell.NewStandIn()
	}
	if cfg.Updater != nil {
		cfg.Updater.OnRestart(a.Quit)
	}
	if cfg.Headless {
		a.displays = parseDisplays(os.Getenv("ONEAPP_DISPLAYS"))
	}
	register(a)
	a.startDisplay()
	return a, nil
}

// Run creates an app from opts and runs it until it quits. It returns nil
// when the app ended normally.
func Run(opts ...Option) error {
	a, err := New(opts...)
	if err != nil {
		return err
	}
	defer a.Close()
	return a.Run(context.Background())
}

// Close closes every window and the connection. It is safe to call twice.
// Called from inside the loop, from a click for instance, it asks the app to
// quit and returns; call it again once Run has returned to release the rest,
// as the function [Run] does.
func (a *App) Close() error {
	if a.inLoopCall() {
		a.Quit()
		return nil
	}
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	a.endLife()
	unregister(a)
	for _, w := range append([]*Window(nil), a.windows...) {
		w.destroy()
	}
	a.stopReload()
	if a.srv != nil {
		a.srv.Close()
	}
	if a.a11yWatch != nil {
		a.a11yWatch.Close()
	}
	if a.instance != nil {
		a.instance.Close()
	}
	for _, t := range a.trays {
		t.Close()
	}
	desktopMu.Lock()
	if a.desktop != nil {
		a.desktop.Close()
	}
	desktopMu.Unlock()
	a.closeServices()
	a.stopFetches()
	a.spelling.close()
	return a.plat.Close()
}

// Platform returns the platform application, for what oneapp does not wrap
// (the clipboard, the shell, the input injector).
func (a *App) Platform() *oneplatform.App { return a.plat }

// Backend names a window system, as oneplatform.BackendKind spells it.
type Backend string

// The window systems [App.Backend] reports.
const (
	BackendWayland  Backend = "wayland"
	BackendX11      Backend = "x11"
	BackendWin32    Backend = "win32"
	BackendCocoa    Backend = "cocoa"
	BackendHeadless Backend = "headless"
)

// Backend reports the window system in use.
func (a *App) Backend() Backend { return Backend(a.plat.Backend().String()) }

// harnessBackend is the name the harness's answers give the window system.
func (a *App) harnessBackend() string {
	switch a.plat.Backend() {
	case oneplatform.BackendWayland:
		return "Wayland"
	case oneplatform.BackendX11:
		return "X11"
	case oneplatform.BackendCocoa:
		return "Cocoa"
	case oneplatform.BackendHeadless:
		return "Headless"
	}
	// The number is what the harness has always said here.
	return fmt.Sprint(a.plat.Backend())
}

// Windows lists the open windows, oldest first.
func (a *App) Windows() []*Window { return append([]*Window(nil), a.windows...) }

// Main returns the first main window still open, or nil.
func (a *App) Main() *Window {
	for _, w := range a.windows {
		if w.isMain() && !w.closed {
			return w
		}
	}
	return nil
}

// Context returns a context that is cancelled when the app ends: after Quit,
// when the last main window closes, when the context given to [App.Run] ends,
// when Run returns an error, and by Close. A goroutine that waits for the UI
// goroutine selects on it, as the example of [App.OpenURL] does. It is valid
// from [New] on: before Run starts it is not cancelled, and Close cancels it
// even for an app that never ran. A program that drives [App.Step] itself ends
// the app with Close after an error. It is the context [App.Go] gives its work,
// and may be called from any goroutine.
func (a *App) Context() context.Context { return a.life }

// Post queues fn to run on the UI goroutine and wakes the loop. It is safe
// from any goroutine and reports false, running nothing, once the app ended.
func (a *App) Post(fn func()) bool {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return false
	}
	a.posts = append(a.posts, fn)
	a.mu.Unlock()
	a.plat.Wake()
	return true
}

// Do runs fn on the UI goroutine and waits for it; on the UI goroutine itself
// it runs fn at once. It returns ErrClosed when the app ended first and ctx's
// error when ctx ended first.
func (a *App) Do(ctx context.Context, fn func()) error {
	if a.inLoopCall() {
		a.mu.Lock()
		closed := a.closed
		a.mu.Unlock()
		if closed {
			return ErrClosed
		}
		fn()
		return nil
	}
	done := make(chan struct{})
	if !a.Post(func() { fn(); close(done) }) {
		return ErrClosed
	}
	select {
	case <-done:
		return nil
	case <-a.life.Done():
		// fn may have run just before the end.
		select {
		case <-done:
			return nil
		default:
			return ErrClosed
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Quit asks the app to end: windows close and Run returns. It is safe from any goroutine.
func (a *App) Quit() {
	a.mu.Lock()
	a.quit = true
	a.mu.Unlock()
	a.plat.Wake()
}

// Invalidate brings every window's page up to date and draws it.
func (a *App) Invalidate() {
	for _, w := range a.windows {
		w.Invalidate()
	}
}

func (a *App) nowMS() float64 { return float64(time.Since(a.start)) / float64(time.Millisecond) }

// Run opens the main window and runs the event loop until the app quits: the
// last main window closed (unless WithKeepAlive), Quit, or ctx ended. A second
// copy of a single-instance app hands its arguments over and returns nil.
func (a *App) Run(ctx context.Context) error {
	if a.inLoopCall() {
		return errLoopRunning
	}
	if err := a.Start(ctx); err != nil {
		a.finish()
		return err
	}
	if a.handedOver {
		return nil
	}
	for {
		running, err := a.Step(ctx, -1)
		if err != nil {
			a.finish()
			return err
		}
		if !running {
			return nil
		}
	}
}

// Start opens the main window and the harness without running the loop, for a
// program that drives the loop itself with Step, or one that sets up what needs
// a window (a menu bar, a tray icon) before Run. Run calls it; a second call
// does nothing.
func (a *App) Start(ctx context.Context) error {
	if a.inLoopCall() {
		return errLoopRunning
	}
	if a.started {
		return nil
	}
	a.started = true
	defer a.enterUI()()
	a.ctx = ctx
	// A later copy of a single-instance app hands over and ends before it claims
	// anything else: no accessibility bus, no harness.
	handedOver, err := a.acquireInstance(ctx)
	if err != nil {
		return err
	}
	if handedOver {
		a.handedOver = true
		a.finish()
		return nil
	}
	if err := a.startAccessibility(); err != nil {
		return err
	}
	a.startMacDesktop(ctx)
	a.startReload()
	a.deliverArgs(os.Args[1:])
	if onWindows() {
		a.Post(func() { a.deliverToast(os.Args[1:]) })
	}
	if err := a.startHarness(); err != nil {
		return err
	}
	if !a.cfg.StartHidden {
		if _, err := a.openMain(); err != nil {
			return err
		}
	}
	if a.cfg.OnDocument != nil && len(os.Args) > 1 {
		a.Post(func() { a.openDocuments(os.Args[1:]) })
	}
	return nil
}

// Step runs one turn of the loop: queued posts, platform events, due timers
// and the frames that changed. It then waits for something to happen, at most
// wait (zero polls without waiting, negative waits until there is work), and
// reports whether the app is still running. Run is a loop of Step. Step must
// be called from one goroutine, the UI goroutine.
func (a *App) Step(ctx context.Context, wait time.Duration) (running bool, err error) {
	if a.inLoopCall() {
		return false, errLoopRunning
	}
	defer a.enterUI()()
	a.inLoop = true
	a.runPosts()
	a.pumpEvents()
	a.guard(FaultUI, func() { a.sched.runDue(time.Now()) })
	a.frames()
	a.observeWindows()
	a.inLoop = false
	if a.Closed() || a.handedOver || (!a.hasMain() && !a.cfg.KeepAlive && len(a.trays)+a.pendingTrays == 0) || a.plat.QuitRequested() {
		for _, w := range append([]*Window(nil), a.windows...) {
			w.destroy()
		}
		a.finish()
		return false, nil
	}
	pump := a.waitFor()
	switch {
	case wait == 0:
		pump = -1
	case wait > 0 && (pump == 0 || pump > wait):
		pump = wait
	}
	if err := a.pumpPlatform(ctx, pump); err != nil {
		if ctx.Err() != nil {
			a.finish()
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// turnInMenu is a turn of the loop while a system menu holds the event wait
// (macOS): posted work, the harness's included, timers and drawing go on. A
// menu is closed when the app is asked to end.
func (a *App) turnInMenu() {
	if a.inLoop {
		return
	}
	a.inLoop = true
	defer func() { a.inLoop = false }()
	a.runPosts()
	a.pumpEvents()
	a.guard(FaultUI, func() { a.sched.runDue(time.Now()) })
	a.frames()
	a.observeWindows()
	if a.Closed() || a.ctx != nil && a.ctx.Err() != nil {
		for _, w := range a.windows {
			if !w.closed {
				w.closeMenu()
			}
		}
	}
}

// pumpPlatform waits for the window system for at most d: 0 without bound, a
// negative d not at all.
func (a *App) pumpPlatform(ctx context.Context, d time.Duration) error {
	switch {
	case d < 0:
		if err := a.plat.Poll(); err != nil {
			return err
		}
		return ctx.Err()
	case d == 0:
		return a.plat.Wait(ctx)
	}
	waiting, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	err := a.plat.Wait(waiting)
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return nil
	}
	return err
}

// finish marks the app ended: later Post calls report false.
func (a *App) finish() {
	a.mu.Lock()
	a.closed = true
	a.mu.Unlock()
	// Ended first, so that whoever the context releases finds Post refusing.
	a.endLife()
	a.stopDisplay()
}

// Closed reports whether the app has ended or been asked to: after Quit was
// processed, once the last main window closed, and after Close.
func (a *App) Closed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.closed || a.quit
}

// hasMain reports whether any main window is open; popups, dialogs and
// windows opened with WithMainWindow do not keep the app alive.
func (a *App) hasMain() bool { return a.Main() != nil }

func (a *App) runPosts() {
	for {
		a.mu.Lock()
		p := a.posts
		a.posts = nil
		a.mu.Unlock()
		if len(p) == 0 {
			return
		}
		for _, f := range p {
			a.guard(FaultUI, f)
		}
	}
}

func (a *App) pumpEvents() {
	for {
		ev, ok := a.plat.Next()
		if !ok {
			return
		}
		a.route(ev)
	}
}

func (a *App) route(ev event.Event) {
	if _, ok := ev.(event.QuitRequested); ok {
		a.mu.Lock()
		a.quit = true
		a.mu.Unlock()
		return
	}
	if _, ok := ev.(event.MenuHostChanged); ok {
		a.reattachMenuBars()
		return
	}
	if _, ok := ev.(event.DisplaysChanged); ok {
		for fn := range a.onDisplays.All() {
			a.guard(FaultEventHandler, fn)
		}
		return
	}
	if r, ok := ev.(event.AppReopened); ok {
		a.reopen(r.Visible)
		return
	}
	if l, ok := ev.(event.Lifecycle); ok {
		a.lifecycle(platformLifecycle(l.State))
		return
	}
	w := a.byID[ev.WindowID()]
	if w == nil {
		return
	}
	if m, ok := ev.(event.MenuChosen); ok {
		w.choose(m.ID)
		return
	}
	if b, ok := ev.(event.PointerButton); ok && b.Down {
		w.dismissPopups()
	}
	w.handle(ev)
}

// reopen answers a click on the Dock icon: the window hidden last comes back
// when none is on screen, then the OnReopen functions run.
func (a *App) reopen(hadVisibleWindow bool) {
	if !hadVisibleWindow && !a.cfg.KeepHiddenOnReopen {
		var last *Window
		for _, w := range a.windows {
			if !w.closed && w.hidden && (last == nil || w.hiddenAt > last.hiddenAt) {
				last = w
			}
		}
		if last != nil {
			last.Show()
		}
	}
	for f := range a.onReopen.All() {
		a.guard(FaultUI, func() { f(hadVisibleWindow) })
	}
}

// OnReopen registers fn to run on the UI goroutine when the user asks for the
// running app again: on macOS, a click on its Dock icon. Other systems never
// ask. hadVisibleWindow says whether a window was on screen; when none was,
// the window hidden last has been shown before fn runs, unless
// WithShowWindowOnReopen turned that off.
// The returned function removes it.
func (a *App) OnReopen(fn func(hadVisibleWindow bool)) (remove func()) {
	return a.onReopen.Add(fn)
}

// dismissPopups closes the popups that hold input over a press in the window
// they came from. A window system sends such a press to the window and leaves
// the popups to the program.
func (w *Window) dismissPopups() {
	for _, o := range append([]*Window(nil), w.app.windows...) {
		if !o.closed && o.parent == w && o.role == RolePopup && o.spec.popup != nil && o.spec.popup.Grab {
			o.destroy()
		}
	}
}

func (a *App) frames() {
	now := a.nowMS()
	for _, w := range append([]*Window(nil), a.windows...) {
		if w.closed {
			continue
		}
		w.defaults()
		w.tick(now)
		w.frame()
		if at := w.trimAt(); !at.IsZero() && !time.Now().Before(at) {
			w.trim()
		}
	}
	// Windows closed while handling input leave the list.
	k := a.windows[:0]
	for _, w := range a.windows {
		if !w.closed {
			k = append(k, w)
		}
	}
	a.windows = k
}

// waitFor returns how long the pump may sleep: -1 for no wait, 0 for until
// something happens, otherwise the time to the next timer or page wake.
func (a *App) waitFor() time.Duration {
	a.mu.Lock()
	pending := len(a.posts) > 0
	a.mu.Unlock()
	if pending {
		return -1
	}
	var next time.Time
	set := func(t time.Time) {
		if next.IsZero() || t.Before(next) {
			next = t
		}
	}
	if t, ok := a.sched.next(); ok {
		set(t)
	}
	now := a.nowMS()
	for _, w := range a.windows {
		if w.closed {
			continue
		}
		at := w.doc.NextWake(now)
		w.wakeAt = at
		if w.needsFrame() {
			return -1
		}
		if at := w.trimAt(); !at.IsZero() {
			set(at)
		}
		if w.hidden {
			continue
		}
		if at < 1e15 {
			set(a.start.Add(time.Duration(at * float64(time.Millisecond))))
		}
	}
	if next.IsZero() {
		return 0
	}
	d := time.Until(next)
	if d < time.Millisecond {
		d = time.Millisecond
	}
	return d
}
