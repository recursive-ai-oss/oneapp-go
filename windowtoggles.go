package oneapp

import (
	"fmt"

	"recursiveai.org/go/oneplatform/appearance"
)

// WithPrintShortcut turns Ctrl+P (Command+P on macOS) on or off, for an app
// with its own printing. On by default.
func WithPrintShortcut(on bool) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.windows.noPrintKey = !on },
		window: func(c *config) { c.printKey = &on },
	}
}

// PrintShortcut reports whether the print key prints this window's page.
func (w *Window) PrintShortcut() bool { return toggle(w.spec.printKey, !w.app.cfg.windows.noPrintKey) }

// SetPrintShortcut turns the print key on or off.
func (w *Window) SetPrintShortcut(on bool) { w.spec.printKey = &on }

// WithTransparent lets the desktop show through wherever the window's page
// paints no background. It is drawn on the CPU. Opening fails where the window
// system cannot do it. On Windows the window has no system frame, so pair it
// with [WithDecorations] and [DecorationsNone] and draw your own. Off by default.
func WithTransparent(on bool) WindowOption {
	return windowOption(func(c *config) { c.transparent = on })
}

// WithFindShortcut turns Ctrl+F (Command+F on macOS) opening the find bar on
// or off, for an app with its own search. On by default.
func WithFindShortcut(on bool) WindowOption {
	return scopedOption{
		app:    func(c *config) { c.windows.noFindKey = !on },
		window: func(c *config) { c.findKey = &on },
	}
}

// WithTabWrap makes Tab at the last element of a page start over at the first.
// On by default; off, it leaves the page.
func WithTabWrap(on bool) WindowOption {
	return windowOption(func(c *config) { c.windows.noTabWrap = !on })
}

// ZoomShortcuts reports whether the keyboard and wheel zoom this window.
func (w *Window) ZoomShortcuts() bool { return toggle(w.spec.zoomKeys, !w.app.cfg.NoZoomShortcuts) }

// SetZoomShortcuts turns them on or off.
func (w *Window) SetZoomShortcuts(on bool) { w.spec.zoomKeys = &on }

// FindShortcut reports whether the find key opens this window's find bar.
func (w *Window) FindShortcut() bool { return toggle(w.spec.findKey, !w.app.cfg.windows.noFindKey) }

// SetFindShortcut turns the find key on or off.
func (w *Window) SetFindShortcut(on bool) { w.spec.findKey = &on }

// FollowsTextScale reports whether the page grows with the desktop's text size.
func (w *Window) FollowsTextScale() bool { return toggle(w.spec.followText, !w.app.cfg.NoTextScale) }

// SetFollowTextScale turns that on or off.
func (w *Window) SetFollowTextScale(on bool) {
	w.spec.followText = &on
	w.applyView()
}

// TextScale is the factor the desktop's text size enlarges this page by: 1
// where the window does not follow it.
func (w *Window) TextScale() float64 {
	if !w.FollowsTextScale() {
		return 1
	}
	return w.app.textScale()
}

func toggle(own *bool, app bool) bool {
	if own != nil {
		return *own
	}
	return app
}

// ColorScheme returns the window's own choice, SchemeSystem when it has none.
func (w *Window) ColorScheme() ColorScheme { return w.disp.scheme }

// ColorScheme returns the app's choice, SchemeSystem when it has none.
func (a *App) ColorScheme() ColorScheme { return a.display.scheme }

// SystemAppearance is what the desktop asks of programs.
type SystemAppearance struct {
	Scheme        ColorScheme // SchemeLight or SchemeDark
	ReducedMotion bool
	HighContrast  bool
	TextScale     float64 // 1 is the default size
}

// String describes the preferences for logs.
func (s SystemAppearance) String() string {
	return fmt.Sprintf("scheme=%v reducedMotion=%t highContrast=%t textScale=%g", s.Scheme, s.ReducedMotion, s.HighContrast, s.TextScale)
}

// SystemAppearance returns the desktop's preferences, whatever the app's own
// choices are. UI goroutine only.
func (a *App) SystemAppearance() SystemAppearance {
	sys, o := a.display.system, a.display.override
	s := SystemAppearance{Scheme: SchemeLight, ReducedMotion: sys.ReducedMotion, HighContrast: sys.HighContrast, TextScale: sys.TextScale}
	dark := sys.Scheme == appearance.SchemeDark
	if o.dark != nil {
		dark = *o.dark
	}
	if dark {
		s.Scheme = SchemeDark
	}
	if o.reducedMotion != nil {
		s.ReducedMotion = *o.reducedMotion
	}
	if o.textScale != nil {
		s.TextScale = *o.textScale
	}
	if !(s.TextScale > 0) {
		s.TextScale = 1
	}
	return s
}

// OnSystemAppearance registers fn to be called on the UI goroutine when the
// desktop's preferences change.
// The returned function removes it.
func (a *App) OnSystemAppearance(fn func(SystemAppearance)) (remove func()) {
	if a.onAppearance.Len() == 0 {
		a.appearance = a.SystemAppearance()
	}
	return a.onAppearance.Add(fn)
}

func (a *App) noteAppearance() {
	if a.onAppearance.Len() == 0 {
		return
	}
	now := a.SystemAppearance()
	if now == a.appearance {
		return
	}
	a.appearance = now
	for fn := range a.onAppearance.All() {
		a.guard(FaultEventHandler, func() { fn(now) })
	}
}

// DeliverDocument hands the app a file as if the system had opened it with the
// app, on the next turn of the loop. It reports false when the file cannot be
// opened or the app takes no documents. It may be called from any goroutine.
func (a *App) DeliverDocument(path string) bool { return a.openDocument(path) }
