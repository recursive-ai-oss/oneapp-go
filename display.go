package oneapp

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"runtime"
	"runtime/debug"
	"slices"
	"time"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/appearance"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

// This file holds what decides how a window's page is shown: the zoom, the
// desktop's appearance preferences and the app's choices over them, and the
// memory an idle or hidden window gives back.

// ColorScheme is an app's or window's choice of light or dark.
type ColorScheme uint8

// The colour scheme choices. SchemeSystem, the zero value, follows the desktop.
const (
	SchemeSystem ColorScheme = iota
	SchemeLight
	SchemeDark
)

// String returns "system", "light" or "dark".
func (s ColorScheme) String() string {
	switch s {
	case SchemeLight:
		return "light"
	case SchemeDark:
		return "dark"
	}
	return "system"
}

// The limits of a window's zoom factor.
const (
	MinZoom = 0.25
	MaxZoom = 5.0
)

// ErrZoom is returned (wrapped) for a zoom factor outside [MinZoom, MaxZoom].
var ErrZoom = fmt.Errorf("%w: zoom factor", ErrOutOfRange)

// defaultIdleTrim is how long a page stays unchanged before it gives back the
// memory it keeps only to make its next change fast.
const defaultIdleTrim = 5 * time.Second

var zoomLevels = []float64{0.25, 0.33, 0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2, 2.5, 3, 4, 5}

// ZoomLevels returns the factors ZoomIn and ZoomOut step through, ascending.
func ZoomLevels() []float64 { return slices.Clone(zoomLevels) }

// WithColorScheme fixes light or dark. Given to New it is the app's choice for
// every window; given to NewWindow it is that window's own, over the app's.
// SchemeSystem, the default, follows the desktop.
func WithColorScheme(s ColorScheme) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.ColorScheme = s },
		window: func(c *config) { c.scheme = s },
	}
}

// WithZoom sets the zoom windows open at (1 is 100%): every window's when given
// to New, one window's when given to NewWindow. Values are held to
// [MinZoom, MaxZoom].
func WithZoom(factor float64) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.Zoom = factor },
		window: func(c *config) { c.zoom = factor },
	}
}

// WithZoomShortcuts turns zooming with Ctrl (Command on macOS) and plus, minus,
// 0 or the wheel on or off, for an app with its own zoom. On by default.
func WithZoomShortcuts(on bool) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.NoZoomShortcuts = !on },
		window: func(c *config) { c.zoomKeys = &on },
	}
}

// WithFollowTextScale says whether pages grow with the desktop's text size. On
// by default; turn it off for an app that has its own size setting.
func WithFollowTextScale(on bool) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.NoTextScale = !on },
		window: func(c *config) { c.followText = &on },
	}
}

// WithIdleTrim sets how long a window's page stays unchanged before it frees
// its caches (default five seconds). A negative duration never trims. A hidden
// window trims at once.
func WithIdleTrim(d time.Duration) Option { return appOption(func(c *config) { c.IdleTrim = d }) }

// appearanceOverride replaces parts of the desktop's preferences, for tests
// and tools; nothing on the machine changes. A nil field follows the desktop.
type appearanceOverride struct {
	dark, reducedMotion, reducedTransparency, forcedColors *bool
	contrast                                               *onerender.Contrast
	textScale                                              *float64
	pointer, anyPointer                                    *onerender.PointerKind
	bothPointers                                           bool // any-pointer matches fine and coarse
	hover, anyHover                                        *bool
	accent                                                 *color.RGBA
}

// appDisplay is the app's share of the display state. UI goroutine only.
type appDisplay struct {
	system   appearance.Settings
	override appearanceOverride
	scheme   ColorScheme
	watcher  *appearance.Watcher
}

// windowDisplay is a window's share of the display state. UI goroutine only.
type windowDisplay struct {
	zoom      float64 // 0 means 1
	scheme    ColorScheme
	wheel     float64          // zoom wheel travel not yet worth a step, in notches
	lastEvent *onerender.Event // the last keydown or wheel the page dispatched
	cursor    string           // CSS keyword of the pointer shape
	changed   time.Time        // when the page last drew
	trimmed   bool
}

func (a *App) startDisplay() {
	a.display.scheme = a.cfg.ColorScheme
	if a.cfg.Headless {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		apply := func() {
			if w := a.display.watcher; w != nil {
				a.display.system = w.Settings()
				a.applyAppearance()
			}
		}
		// A change can arrive before Watch returns; apply reads the newest values.
		w, err := appearance.Watch(ctx, func(appearance.Settings) { a.Post(apply) })
		if err != nil {
			return // no settings portal: the defaults stand
		}
		if !a.Post(func() { a.display.watcher = w; apply() }) {
			w.Close()
		}
	}()
}

func (a *App) stopDisplay() {
	if w := a.display.watcher; w != nil {
		a.display.watcher = nil
		w.Close()
	}
}

func (a *App) applyAppearance() {
	for _, w := range a.windows {
		if !w.closed && w.doc != nil {
			w.applyView()
		}
	}
}

// textScale is the factor the desktop enlarges text by, as this app follows it.
func (a *App) textScale() float64 {
	s := a.display.system.TextScale
	if o := a.display.override.textScale; o != nil {
		s = *o
	}
	if !(s >= 0.5 && s <= 3) {
		return 1
	}
	return s
}

// Zoom returns the window's zoom factor (1 is 100%).
func (w *Window) Zoom() float64 {
	if w.disp.zoom == 0 {
		return 1
	}
	return w.disp.zoom
}

// SetZoom sets the window's zoom factor: the page lays out in the window's
// size divided by it, and devicePixelRatio and resolution media queries
// follow. It returns an error matching ErrZoom for a factor outside
// [MinZoom, MaxZoom]. Call it on the UI goroutine.
func (w *Window) SetZoom(factor float64) error {
	if !(factor >= MinZoom && factor <= MaxZoom) {
		return fmt.Errorf("%w: %g", ErrZoom, factor)
	}
	w.disp.zoom = factor
	w.applyView()
	return nil
}

// ZoomIn steps to the next larger of ZoomLevels. UI goroutine only.
func (w *Window) ZoomIn() { w.stepZoom(1) }

// ZoomOut steps to the next smaller of ZoomLevels. UI goroutine only.
func (w *Window) ZoomOut() { w.stepZoom(-1) }

// ResetZoom returns to the zoom windows open at. UI goroutine only.
func (w *Window) ResetZoom() {
	w.disp.zoom = clampZoom(w.app.cfg.Zoom)
	w.applyView()
}

func clampZoom(f float64) float64 {
	if !(f > 0) {
		return 1
	}
	return min(max(f, MinZoom), MaxZoom)
}

func (w *Window) stepZoom(dir int) {
	z := w.Zoom()
	const eps = 1e-9
	if dir > 0 {
		for _, l := range zoomLevels {
			if l > z+eps {
				_ = w.SetZoom(l)
				return
			}
		}
		return
	}
	for i := len(zoomLevels) - 1; i >= 0; i-- {
		if zoomLevels[i] < z-eps {
			_ = w.SetZoom(zoomLevels[i])
			return
		}
	}
}

// pageScale is how many logical window pixels one CSS pixel covers: the zoom
// times the desktop's text scale.
func (w *Window) pageScale() float64 { return w.Zoom() * w.TextScale() }

// pageView is the viewport in CSS pixels and the device pixels per CSS pixel
// the page should have now.
func (w *Window) pageView() (vw, vh, dpr float64) {
	cw, ch := w.plat.Size()
	z := w.pageScale()
	return float64(cw) / z, float64(ch) / z, w.plat.Scale() * z
}

// SetColorScheme fixes light or dark for this window over the app's choice.
// UI goroutine only.
func (w *Window) SetColorScheme(s ColorScheme) { w.disp.scheme = s; w.applyView() }

// SetColorScheme fixes light or dark for the app's windows. UI goroutine only.
func (a *App) SetColorScheme(s ColorScheme) { a.display.scheme = s; a.applyAppearance() }

// DarkScheme reports whether the window's page is shown with the dark scheme.
// UI goroutine only.
func (w *Window) DarkScheme() bool { return w.media().DarkScheme }

// media computes the media features the window's page answers with.
func (w *Window) media() onerender.MediaFeatures {
	a := w.app
	sys, o := a.display.system, a.display.override
	m := onerender.MediaFeatures{DarkScheme: sys.Scheme == appearance.SchemeDark, ReducedMotion: sys.ReducedMotion}
	if sys.HighContrast {
		m.Contrast = onerender.ContrastMore
	}
	pick := func(p *bool, v *bool) {
		if p != nil {
			*v = *p
		}
	}
	pick(o.dark, &m.DarkScheme)
	for _, s := range []ColorScheme{a.display.scheme, w.disp.scheme} {
		if s != SchemeSystem {
			m.DarkScheme = s == SchemeDark
		}
	}
	pick(o.reducedMotion, &m.ReducedMotion)
	pick(o.reducedTransparency, &m.ReducedTransparency)
	pick(o.forcedColors, &m.ForcedColors)
	if o.contrast != nil {
		m.Contrast = *o.contrast
	}
	if o.pointer != nil {
		m.Pointer, m.AnyPointer = *o.pointer, *o.pointer
	}
	if o.anyPointer != nil {
		m.AnyPointer = *o.anyPointer
	}
	if o.hover != nil {
		m.NoHover, m.NoAnyHover = !*o.hover, !*o.hover
	}
	if o.anyHover != nil {
		m.NoAnyHover = !*o.anyHover
	}
	accent, has := sys.Accent, sys.HasAccent
	if o.accent != nil {
		accent, has = *o.accent, true
	}
	if has && !m.ForcedColors {
		text := "#ffffff"
		// Relative luminance (sRGB): a light accent takes black text.
		if 0.2126*float64(accent.R)+0.7152*float64(accent.G)+0.0722*float64(accent.B) > 150 {
			text = "#000000"
		}
		m.SystemColors = map[string]string{"AccentColor": fmt.Sprintf("#%02x%02x%02x", accent.R, accent.G, accent.B), "AccentColorText": text}
	}
	return m
}

// applyView gives the page the viewport and media features the window has now.
func (w *Window) applyView() {
	if w.closed || w.doc == nil {
		return
	}
	w.syncSize()
	m := w.media()
	w.doc.SetMedia(m)
	// The set of devices decides the any-pointer features: a host with a mouse
	// and a touchscreen matches both (Media Queries Level 4, section 7.3).
	d := onerender.InputDevices{AnyHover: !m.NoAnyHover}
	switch {
	case w.app.display.override.bothPointers:
		d.Pointers = onerender.PointerCapFine | onerender.PointerCapCoarse
	case m.AnyPointer == onerender.PointerCoarse:
		d.Pointers = onerender.PointerCapCoarse
	case m.AnyPointer != onerender.PointerNone:
		d.Pointers = onerender.PointerCapFine
	}
	w.doc.SetInputDevices(d)
	w.invalid = true
	w.a11yDirty = true
}

// watchInput keeps the last keydown and wheel event the page dispatched, so
// that the zoom shortcuts leave alone what the page cancelled.
func (w *Window) watchInput() {
	keep := func(e *onerender.Event) { w.disp.lastEvent = e }
	for _, typ := range []string{"keydown", "wheel"} {
		w.doc.Page().AddEventListener(onerender.NodeWindow, typ, keep, onerender.ListenerOptions{Capture: true})
	}
}

func zoomModifier(m keys.Modifiers) bool {
	if runtime.GOOS == "darwin" {
		return m.Has(keys.Meta)
	}
	return m.Has(keys.Control) && !m.Has(keys.Alt)
}

// zoomKey acts on a zoom shortcut after the page has had the key.
func (w *Window) zoomKey(key string, mods keys.Modifiers) {
	if !w.ZoomShortcuts() || !zoomModifier(mods) {
		return
	}
	if e := w.disp.lastEvent; e != nil && e.DefaultPrevented {
		return
	}
	switch key {
	case "=", "+":
		w.ZoomIn()
	case "-", "_":
		w.ZoomOut()
	case "0":
		w.ResetZoom()
	}
}

// wheelNotch is how far one notch of a wheel scrolls, in CSS pixels, as
// desktop browsers do.
const wheelNotch = 48

// wheelInput delivers a wheel turn; with the zoom modifier held it zooms
// instead of scrolling.
func (w *Window) wheelInput(e event.Scroll) {
	mods := native.ModifiersOf(e.Modifiers)
	x, y := w.lastPtr.x, w.lastPtr.y
	dx, dy := float64(e.DX), float64(-e.DY)
	if !w.ZoomShortcuts() || !zoomModifier(e.Modifiers) {
		w.doc.Wheel(x, y, dx*wheelNotch, dy*wheelNotch, false, mods)
		return
	}
	w.disp.lastEvent = nil
	w.doc.WheelConsumed(x, y, dx, dy, true, mods)
	if ev := w.disp.lastEvent; ev != nil && ev.DefaultPrevented {
		return
	}
	// A touchpad's small steps add up to one level.
	w.disp.wheel += dy
	for w.disp.wheel <= -1 {
		w.disp.wheel++
		w.ZoomIn()
	}
	for w.disp.wheel >= 1 {
		w.disp.wheel--
		w.ZoomOut()
	}
}

func (w *Window) idleTrim() time.Duration {
	d := w.app.cfg.IdleTrim
	if d == 0 {
		return defaultIdleTrim
	}
	return d
}

// trimAt is when the window's page is due to give memory back; zero when it
// is not.
func (w *Window) trimAt() time.Time {
	d := w.idleTrim()
	if d < 0 || w.disp.trimmed || !w.drawn {
		return time.Time{}
	}
	return w.disp.changed.Add(d)
}

func (w *Window) trim() {
	if w.idleTrim() < 0 || w.disp.trimmed {
		return
	}
	w.disp.trimmed = true
	w.doc.Page().TrimMemory()
	debug.FreeOSMemory()
}

// cursorKeyword is the CSS keyword of the pointer shape the window shows.
func (w *Window) cursorKeyword() string {
	if w.disp.cursor == "" || w.disp.cursor == "auto" {
		return "default"
	}
	return w.disp.cursor
}

// cursorFor maps a CSS cursor keyword (CSS UI 4 section 8.1.1) to a platform
// shape; auto and anything unknown are the default arrow.
func cursorFor(kind string) oneplatform.Cursor {
	c, _ := oneplatform.ParseCursor(kind)
	return c
}

// cssPx rounds away the noise of dividing window pixels by a zoom factor.
func cssPx(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// OnDisplaysChanged registers fn to run on the UI goroutine when a display is
// added, removed, moved, resized or rescaled; read [App.Displays] again.
// The returned function removes it.
func (a *App) OnDisplaysChanged(fn func()) (remove func()) {
	return a.onDisplays.Add(fn)
}
