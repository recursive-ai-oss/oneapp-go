package oneapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"recursiveai.org/go/oneplatform/placement"
)

// ErrOutOfRange is returned (wrapped) for a number outside what a call takes.
// [ErrZoom] wraps it.
var ErrOutOfRange = errors.New("oneapp: value out of range")

// ErrWindowOperation is matched (with [errors.Is]) by every
// [*WindowOperationError].
var ErrWindowOperation = errors.New("oneapp: the window system cannot do that")

// WindowOperationError reports a request the window system has no way to
// carry out, such as placing a window on Wayland.
type WindowOperationError struct {
	Op string // "move", "centre", "hide"
}

// Error says which operation the window system cannot do.
func (e *WindowOperationError) Error() string {
	return "oneapp: the window system cannot " + e.Op + " a window"
}

// Is reports whether target is [ErrWindowOperation] or errors.ErrUnsupported.
func (e *WindowOperationError) Is(target error) bool {
	return target == ErrWindowOperation || target == errors.ErrUnsupported
}

// WindowState is how a window fills its display. Being minimized or hidden is
// separate from it.
type WindowState uint8

// The window states.
const (
	StateNormal WindowState = iota
	StateMaximized
	StateFullscreen
)

// String returns "normal", "maximized" or "fullscreen".
func (s WindowState) String() string {
	switch s {
	case StateMaximized:
		return "maximized"
	case StateFullscreen:
		return "fullscreen"
	}
	return "normal"
}

// Display is one screen of the desktop. Rectangles are in device pixels of the
// desktop.
type Display struct {
	// Bounds is the whole screen and WorkArea what panels and docks leave free.
	Bounds, WorkArea Rect
	// Scale is the screen's device pixels per logical pixel.
	Scale float64
	// Primary marks the primary screen.
	Primary bool
}

// WindowEvent is a change of a window: one of the Window…Event types.
type WindowEvent interface{ windowEvent() }

// WindowStateEvent says a window became normal, maximized or fullscreen.
// State is the new state.
type WindowStateEvent struct{ State WindowState }

// WindowMinimizeEvent says a window was minimized or came back.
// Minimized reports the new state.
type WindowMinimizeEvent struct{ Minimized bool }

// WindowFocusEvent says a window gained or lost keyboard focus.
// Focused reports whether the window now has the focus.
type WindowFocusEvent struct{ Focused bool }

// WindowBoundsEvent carries a window's new place and size in device pixels.
// Bounds is the new place and size.
type WindowBoundsEvent struct{ Bounds Rect }

// WindowScaleEvent says a window moved to a display of another scale.
// Scale is the new device pixels per logical pixel.
type WindowScaleEvent struct{ Scale float64 }

// WindowZoomEvent says a window's page zoom changed.
// Zoom is the new factor.
type WindowZoomEvent struct{ Zoom float64 }

func (WindowStateEvent) windowEvent()    {}
func (WindowMinimizeEvent) windowEvent() {}
func (WindowFocusEvent) windowEvent()    {}
func (WindowBoundsEvent) windowEvent()   {}
func (WindowScaleEvent) windowEvent()    {}
func (WindowZoomEvent) windowEvent()     {}

// windowConfig is the part of config about windows' places and events.
type windowsConfig struct {
	onEvent    func(*Window, WindowEvent)
	keyPreview func(*Window, KeyStroke) bool
	keyRest    func(*Window, KeyStroke)
	trace      Trace
	noTabWrap  bool
	onSubmit   func(*Window, FormSubmission)
	onRejected func(*Window, *ChangeRejected)
	noFindKey  bool
	noPrintKey bool
}

// WithWindowEvents calls fn on the UI goroutine whenever a window changes
// state, focus, place, scale or zoom.
func WithWindowEvents(fn func(*Window, WindowEvent)) WindowOption {
	return windowOption(func(c *config) { c.windows.onEvent = fn })
}

// WithState opens the window maximized or fullscreen.
func WithState(s WindowState) WindowOption {
	return windowOption(func(c *config) { c.openState = s })
}

// WithRememberPlacement keeps a window's place, size and state between runs
// under id, in windows.json of the state folder (see [App.StateDir]), and opens
// it there next time. "main" is the usual id of the main window. A record that
// cannot be read is ignored.
func WithRememberPlacement(id string) WindowOption {
	return windowOption(func(c *config) { c.placementID = id })
}

// WithPosition opens the window at x, y in device pixels of the desktop, where
// the window system lets a program place its windows.
func WithPosition(x, y int) WindowOption {
	return windowOption(func(c *config) { c.at, c.atX, c.atY = true, x, y })
}

// WithCentered opens the window in the middle of the primary display's work
// area, where the window system lets a program place its windows.
func WithCentered(on bool) WindowOption {
	return windowOption(func(c *config) { c.centered = on })
}

// virtualWindow is what a headless window is told by the desktop that is not
// there.
type virtualWindow struct{ x, y int }

// observed is what was last reported of a window.
type observed struct {
	valid              bool
	state              WindowState
	minimized, focused bool
	bounds             Rect
	scale, zoom        float64
	normal             placement.Rect // the rectangle to restore to
	stored             string         // the record last written
	minW, minH         int
	maxW, maxH         int
}

// State returns whether the window is normal, maximized or fullscreen.
func (w *Window) State() WindowState {
	switch {
	case w.plat.Fullscreen():
		return StateFullscreen
	case w.plat.Maximized():
		return StateMaximized
	}
	return StateNormal
}

// Minimized reports whether the window is minimized.
func (w *Window) Minimized() bool { return w.plat.Minimized() }

// Focused reports whether the window has keyboard focus.
func (w *Window) Focused() bool { return w.plat.Focused() }

// Focus asks the window system to give the window keyboard focus.
func (w *Window) Focus() error { return w.plat.Activate("") }

// CanPlace reports whether a program may move its windows here.
func (w *Window) CanPlace() bool { return w.app.cfg.Headless || w.plat.CanPlace() }

// CanHide reports whether [Window.Hide] works here.
func (w *Window) CanHide() bool { return w.app.cfg.Headless || w.plat.CanHide() }

// Bounds returns the window's content rectangle in device pixels. X and Y are
// zero where the window system does not tell them.
func (w *Window) Bounds() Rect {
	pw, ph := w.plat.PixelSize()
	x, y := w.virtual.x, w.virtual.y
	if !w.app.cfg.Headless {
		px, py := w.plat.Position()
		sc := w.plat.Scale()
		x, y = int(math.Round(float64(px)*sc)), int(math.Round(float64(py)*sc))
	}
	return Rect{X: float64(x), Y: float64(y), Width: float64(pw), Height: float64(ph)}
}

// NormalBounds returns the rectangle the window goes back to when it leaves
// maximized or fullscreen.
func (w *Window) NormalBounds() Rect {
	w.noteNormal()
	n := w.seen.normal
	return Rect{X: float64(n.X), Y: float64(n.Y), Width: float64(n.Width), Height: float64(n.Height)}
}

func (w *Window) noteNormal() {
	if w.State() == StateNormal && !w.Minimized() {
		b := w.Bounds()
		w.seen.normal = placement.Rect{X: int(b.X), Y: int(b.Y), Width: int(b.Width), Height: int(b.Height)}
	}
}

// Maximize fills the window's display's work area with it.
func (w *Window) Maximize() { w.setState(StateMaximized) }

// SetFullscreen makes the window cover its display, or ends that. It is
// the window's fullscreen, not an element's (see [Window.RequestFullscreen]).
func (w *Window) SetFullscreen(on bool) {
	if on {
		w.setState(StateFullscreen)
	} else if w.State() == StateFullscreen {
		w.setState(StateNormal)
	}
}

// Restore brings a minimized, maximized or fullscreen window back.
func (w *Window) Restore() {
	if w.Minimized() {
		w.plat.Restore()
		w.invalid = true
		w.app.observeWindows()
		return
	}
	w.setState(StateNormal)
}

func (w *Window) setState(s WindowState) {
	w.noteNormal()
	switch s {
	case StateMaximized:
		if w.plat.Fullscreen() {
			w.plat.SetFullscreen(false)
		}
		w.plat.Maximize()
	case StateFullscreen:
		w.plat.SetFullscreen(true)
	default:
		if w.plat.Fullscreen() {
			w.plat.SetFullscreen(false)
			if !w.app.cfg.Headless {
				w.unzoomAfterFullscreen(20, 0)
			}
		}
		if w.plat.Maximized() || w.plat.Minimized() {
			w.plat.Restore()
		}
	}
	if w.app.cfg.Headless && len(w.app.displays) > 0 {
		d := w.app.displays[w.displayIndex()]
		switch s {
		case StateMaximized:
			w.place(d.WorkArea)
		case StateFullscreen:
			w.place(d.Bounds)
		default:
			n := w.seen.normal
			w.place(Rect{X: float64(n.X), Y: float64(n.Y), Width: float64(n.Width), Height: float64(n.Height)})
		}
	}
	w.invalid = true
	w.app.observeWindows()
}

// unzoomAfterFullscreen restores a window that leaving fullscreen brings back
// maximized, which it does when it was maximized on the way in. It waits until
// the window has held that state for a while: during the system's animation a
// request to restore is taken for another request to leave fullscreen.
func (w *Window) unzoomAfterFullscreen(tries, settled int) {
	if tries == 0 || w.closed {
		return
	}
	w.app.sched.Schedule(300*time.Millisecond, func() {
		switch {
		case w.closed:
			return
		case w.plat.Fullscreen() || !w.plat.Maximized():
			w.unzoomAfterFullscreen(tries-1, 0)
		case settled < 3:
			w.unzoomAfterFullscreen(tries-1, settled+1)
		default:
			w.plat.Restore()
		}
	})
}

// place puts a headless window at a rectangle.
func (w *Window) place(r Rect) {
	w.virtual.x, w.virtual.y = int(r.X), int(r.Y)
	sc := w.plat.Scale()
	w.plat.Resize(int(math.Round(r.Width/sc)), int(math.Round(r.Height/sc)))
	w.syncSize()
}

// Minimize minimizes the window. Where [Window.CanMinimize] is false it does
// nothing.
func (w *Window) Minimize() {
	w.noteNormal()
	w.plat.Minimize()
	w.trim()
	w.app.observeWindows()
}

// Hide takes the window off the screen, keeping its page. It returns a
// [*WindowOperationError] where the window system cannot.
func (w *Window) Hide() error {
	if !w.CanHide() {
		return &WindowOperationError{"hide"}
	}
	return w.setShown(false)
}

// Show brings a hidden window back. It returns the window system's error when
// the window could not be shown.
func (w *Window) Show() error { return w.setShown(true) }

const maxWindowCoordinate = 1 << 20

// MoveTo puts the window's top left corner at x, y in device pixels.
func (w *Window) MoveTo(x, y int) error {
	if max(x, -x, y, -y) > maxWindowCoordinate {
		return fmt.Errorf("%w: the place", ErrOutOfRange)
	}
	if !w.CanPlace() {
		return &WindowOperationError{"move"}
	}
	if w.app.cfg.Headless {
		w.virtual.x, w.virtual.y = x, y
	} else {
		sc := w.plat.Scale()
		if err := w.plat.MoveTo(int(math.Round(float64(x)/sc)), int(math.Round(float64(y)/sc))); err != nil {
			return &WindowOperationError{"move"}
		}
	}
	w.app.observeWindows()
	return nil
}

// Resize asks for a content size in logical pixels, held to the limits; the
// unit is that of [Window.Size]. The window system may answer with another size.
func (w *Window) Resize(width, height int) error {
	if width < 1 || height < 1 || width > 16384 || height > 16384 {
		return fmt.Errorf("%w: a size of %d x %d", ErrOutOfRange, width, height)
	}
	if o := &w.seen; w.app.cfg.Headless {
		if o.minW > 0 {
			width = max(width, o.minW)
		}
		if o.minH > 0 {
			height = max(height, o.minH)
		}
		if o.maxW > 0 {
			width = min(width, o.maxW)
		}
		if o.maxH > 0 {
			height = min(height, o.maxH)
		}
	}
	w.plat.Resize(width, height)
	w.syncSize()
	w.invalid = true
	w.app.observeWindows()
	return nil
}

// SetSizeLimits bounds what the window can be resized to, in logical pixels;
// 0 is no limit.
func (w *Window) SetSizeLimits(minW, minH, maxW, maxH int) error {
	if min(minW, minH, maxW, maxH) < 0 || max(minW, minH, maxW, maxH) > 16384 {
		return fmt.Errorf("%w: size limits", ErrOutOfRange)
	}
	w.seen.minW, w.seen.minH, w.seen.maxW, w.seen.maxH = minW, minH, maxW, maxH
	w.plat.SetSizeLimits(minW, minH, maxW, maxH)
	return nil
}

// Center puts the window in the middle of its display's work area.
func (w *Window) Center() error {
	if !w.CanPlace() {
		return &WindowOperationError{"centre"}
	}
	ds := w.app.Displays()
	if len(ds) == 0 {
		return nil
	}
	return w.centerOn(ds[w.displayIndex()].WorkArea)
}

func (w *Window) centerOn(a Rect) error {
	b := w.Bounds()
	return w.MoveTo(int(a.X+(a.Width-b.Width)/2), int(a.Y+(a.Height-b.Height)/2))
}

// MoveToDisplay centres the window on the display at index i of
// [App.Displays].
func (w *Window) MoveToDisplay(i int) error {
	ds := w.app.Displays()
	if i < 0 || i >= len(ds) {
		return fmt.Errorf("%w: display %d", ErrOutOfRange, i)
	}
	if !w.CanPlace() {
		return &WindowOperationError{"move"}
	}
	return w.centerOn(ds[i].WorkArea)
}

// Display returns the display holding most of the window, and false where the
// window system gives no screen layout.
func (w *Window) Display() (Display, bool) {
	ds := w.app.Displays()
	if len(ds) == 0 {
		return Display{}, false
	}
	return ds[w.displayIndex()], true
}

func (w *Window) displayIndex() int {
	b := w.Bounds()
	best, area := 0, 0.0
	for i, d := range w.app.Displays() {
		a := max(0, min(b.X+b.Width, d.Bounds.X+d.Bounds.Width)-max(b.X, d.Bounds.X)) *
			max(0, min(b.Y+b.Height, d.Bounds.Y+d.Bounds.Height)-max(b.Y, d.Bounds.Y))
		if a > area {
			best, area = i, a
		}
	}
	return best
}

// Displays returns the desktop's screens, the primary one first. It is empty
// where the window system gives no layout. A headless app takes them from the
// ONEAPP_DISPLAYS variable: "x,y,width,height[,scale]" separated by ";".
func (a *App) Displays() []Display {
	if a.cfg.Headless {
		return slices.Clone(a.displays)
	}
	var out []Display
	scale := 1.0
	if w := a.Main(); w != nil {
		scale = w.Scale()
	}
	for _, d := range a.plat.Displays() {
		// The platform speaks logical pixels of each monitor.
		k := float64(d.Scale)
		if !(k > 0) {
			k = scale
		}
		rect := func(x, y, width, height int) Rect {
			return Rect{X: float64(x) * k, Y: float64(y) * k, Width: float64(width) * k, Height: float64(height) * k}
		}
		out = append(out, Display{Bounds: rect(d.Bounds.X, d.Bounds.Y, d.Bounds.Width, d.Bounds.Height),
			WorkArea: rect(d.WorkArea.X, d.WorkArea.Y, d.WorkArea.Width, d.WorkArea.Height), Scale: k, Primary: d.Primary})
	}
	return out
}

// parseDisplays reads ONEAPP_DISPLAYS; a malformed entry is left out.
func parseDisplays(s string) []Display {
	var out []Display
	for _, part := range strings.SplitN(s, ";", 17) {
		f := strings.Split(part, ",")
		if len(f) < 4 || len(f) > 5 || len(out) == 16 {
			continue
		}
		var n [5]float64
		n[4] = 1
		ok := true
		for i, t := range f {
			v, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
			ok = ok && err == nil && math.Abs(v) <= maxWindowCoordinate
			n[i] = v
		}
		if !ok || n[2] <= 0 || n[3] <= 0 || n[4] <= 0 || n[4] > 8 {
			continue
		}
		r := Rect{X: n[0], Y: n[1], Width: n[2], Height: n[3]}
		out = append(out, Display{Bounds: r, WorkArea: r, Scale: n[4], Primary: len(out) == 0})
	}
	return out
}

// storedPlacement is one window of windows.json.
type storedPlacement struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"width"`
	H     int    `json:"height"`
	State string `json:"state"`
}

const maxPlacementFile = 64 << 10

func (a *App) placementFile() string {
	dir := a.StateDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "windows.json")
}

func (a *App) readPlacements() map[string]storedPlacement {
	m := map[string]storedPlacement{}
	f, err := os.Open(a.placementFile())
	if err != nil {
		return m
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxPlacementFile+1))
	if err != nil || len(b) > maxPlacementFile || json.Unmarshal(b, &m) != nil || m == nil {
		return map[string]storedPlacement{}
	}
	return m
}

// storePlacement writes the window's record if it changed.
func (w *Window) storePlacement() {
	id := w.spec.placementID
	if id == "" || w.Minimized() {
		return
	}
	w.noteNormal()
	n := w.seen.normal
	if n.Width <= 0 || n.Height <= 0 {
		return
	}
	p := storedPlacement{n.X, n.Y, n.Width, n.Height, w.State().String()}
	key := fmt.Sprint(p)
	if key == w.seen.stored {
		return
	}
	w.seen.stored = key
	path := w.app.placementFile()
	if path == "" {
		return
	}
	m := w.app.readPlacements()
	if _, ok := m[id]; !ok && len(m) >= 100 {
		return
	}
	m[id] = p
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	// A crash in the middle must leave the old record.
	if os.WriteFile(path+".new", b, 0o600) == nil {
		os.Rename(path+".new", path)
	}
}

// openPlacement applies the place and state a window was asked to open with.
func (w *Window) openPlacement() {
	s := &w.spec
	w.seen.minW, w.seen.minH, w.seen.maxW, w.seen.maxH = s.MinWidth, s.MinHeight, s.MaxWidth, s.MaxHeight
	state := s.openState
	var saved storedPlacement
	found := false
	if s.placementID != "" {
		saved, found = w.app.readPlacements()[s.placementID]
		found = found && saved.W > 0 && saved.H > 0 && saved.W <= 16384 && saved.H <= 16384 &&
			max(saved.X, -saved.X, saved.Y, -saved.Y) <= maxWindowCoordinate
	}
	switch {
	case found:
		state = StateNormal
		switch saved.State {
		case "maximized":
			state = StateMaximized
		case "fullscreen":
			state = StateFullscreen
		}
		r := placement.Rect{X: saved.X, Y: saved.Y, Width: saved.W, Height: saved.H}
		if w.app.cfg.Headless {
			var screens []placement.Rect
			for _, d := range w.app.displays {
				screens = append(screens, placement.Rect{X: int(d.WorkArea.X), Y: int(d.WorkArea.Y), Width: int(d.WorkArea.Width), Height: int(d.WorkArea.Height)})
			}
			if len(screens) > 0 {
				c := placement.Window{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height, HasPosition: true}.ClampTo(screens)
				r = c.Bounds()
			}
			w.place(Rect{X: float64(r.X), Y: float64(r.Y), Width: float64(r.Width), Height: float64(r.Height)})
		} else {
			sc := w.plat.Scale()
			px := func(v int) int { return int(math.Round(float64(v) / sc)) }
			w.plat.ApplyPlacement(placement.Window{X: px(r.X), Y: px(r.Y), Width: px(r.Width), Height: px(r.Height), HasPosition: w.plat.CanPlace()})
		}
	case s.at:
		w.MoveTo(s.atX, s.atY)
	case s.centered:
		if ds := w.app.Displays(); len(ds) > 0 && w.CanPlace() {
			w.centerOn(ds[0].WorkArea)
		}
	}
	w.noteNormal()
	if state != StateNormal {
		w.setState(state)
	}
}

// observeWindows reports what changed about each window since the last look.
func (a *App) observeWindows() {
	if a.observing {
		return
	}
	a.observing = true
	defer func() { a.observing = false }()
	a.noteAppearance()
	for _, w := range slices.Clone(a.windows) {
		if w.closed {
			continue
		}
		w.observe()
	}
}

func (w *Window) observe() {
	o := &w.seen
	now := observed{state: w.State(), minimized: w.Minimized(), focused: w.Focused(), bounds: w.Bounds(), scale: w.Scale(), zoom: w.Zoom()}
	var events []WindowEvent
	if o.valid {
		if now.state != o.state {
			events = append(events, WindowStateEvent{now.state})
		}
		if now.minimized != o.minimized {
			events = append(events, WindowMinimizeEvent{now.minimized})
		}
		if now.scale != o.scale {
			events = append(events, WindowScaleEvent{now.scale})
		}
		if now.bounds != o.bounds {
			events = append(events, WindowBoundsEvent{now.bounds})
		}
		if now.zoom != o.zoom {
			events = append(events, WindowZoomEvent{now.zoom})
		}
	}
	if now.focused != o.focused {
		events = append(events, WindowFocusEvent{now.focused})
	}
	o.valid, o.state, o.minimized, o.focused, o.bounds, o.scale, o.zoom = true, now.state, now.minimized, now.focused, now.bounds, now.scale, now.zoom
	w.storePlacement()
	if fn := w.spec.windows.onEvent; fn != nil {
		for _, e := range events {
			w.app.guard(FaultEventHandler, func() { fn(w, e) })
		}
	}
}
