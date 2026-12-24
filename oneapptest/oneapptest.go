// Package oneapptest drives an app from a Go test: no window system, no GPU
// and no harness. The app runs headless on the test's goroutine, which is its
// UI goroutine.
//
//	func TestSave(t *testing.T) {
//		app := oneapptest.New(t, func() oneui.Component { return &MainPage{} })
//		app.Type("#greeting", "Hello")
//		app.Click("#count")
//		if got := app.Text("#count"); got != "Clicked 1 times" {
//			t.Error(got)
//		}
//	}
//
// Click and Type end by settling the app. What a goroutine of the app's own
// posts later arrives at the next [App.Settle].
package oneapptest

import (
	"context"
	"testing"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/internal/inspect"
	"recursiveai.org/go/oneui"
)

// App is a headless app under test. Its methods act on one window, the main
// one unless [App.In] chose another, and fail the test when they cannot.
type App struct {
	*oneapp.App
	t      testing.TB
	window *oneapp.Window
}

// New starts a headless app showing root in an 800 x 600 window, and closes it
// when the test ends. The options are applied after those defaults, so they can
// change the size or the id. root may be nil when an option gives the page.
// Desktop services, such as notifications and dialogs, are kept in memory.
func New(t testing.TB, root func() oneui.Component, opts ...oneapp.Option) *App {
	t.Helper()
	all := []oneapp.Option{oneapp.WithID("org.example.test"), oneapp.WithSize(800, 600)}
	if root != nil {
		all = append(all, oneapp.WithRoot(root))
	}
	all = append(append(all, opts...), oneapp.WithHeadless(true))
	app, err := oneapp.New(all...)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		app.Close()
	})
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	a := &App{App: app, t: t}
	a.Settle()
	return a
}

// In returns the app with its methods acting on w, such as a second window.
func (a *App) In(w *oneapp.Window) *App { return &App{App: a.App, t: a.t, window: w} }

func (a *App) target() *oneapp.Window {
	a.t.Helper()
	if a.window != nil {
		return a.window
	}
	if w := a.Main(); w != nil {
		return w
	}
	a.t.Fatal("oneapptest: the app has no window")
	return nil
}

// Settle runs the app until it has nothing left to do: posted functions, due
// timers and frames. It does not wait for timers that are not yet due.
func (a *App) Settle() { inspect.Settle(a.App) }

// Click scrolls the first element matching selector into view and clicks its
// centre. It fails the test when there is none, it is not shown or something
// covers it.
func (a *App) Click(selector string) {
	a.t.Helper()
	if err := inspect.Click(a.target(), selector); err != nil {
		a.t.Fatalf("oneapptest: click %s: %v", selector, err)
	}
}

// Type clicks the field matching selector and types text after what its line
// holds. It fails the test when the element takes no text.
func (a *App) Type(selector, text string) {
	a.t.Helper()
	if err := inspect.Type(a.target(), selector, text); err != nil {
		a.t.Fatalf("oneapptest: type into %s: %v", selector, err)
	}
}

// Text returns what the first element matching selector shows: the value of a
// field, else its text content. It fails the test when nothing matches.
func (a *App) Text(selector string) string {
	a.t.Helper()
	s, ok := inspect.TextOf(a.target(), selector)
	if !ok {
		a.t.Fatalf("oneapptest: nothing matches %s", selector)
	}
	return s
}

// Press presses a key or a shortcut in the window, as "Enter" or "Ctrl+S",
// and settles. Keys are named as in menu shortcuts.
func (a *App) Press(keys string) {
	a.t.Helper()
	if err := inspect.Press(a.target(), keys); err != nil {
		a.t.Fatal(err)
	}
}

// Frames counts the frames the window has put on screen. A headless window puts
// none.
func Frames(w *oneapp.Window) int { return inspect.PresentedFrames(w) }

// Notifications returns the notifications the app has up, oldest first. Calling
// a returned one's OnClick is what a click on it does.
func (a *App) Notifications() []oneapp.Notification {
	n, _ := inspect.Notifications(a.App).([]oneapp.Notification)
	return n
}

// TextOf is [App.Text] of any window, and false when nothing matches.
func TextOf(w *oneapp.Window, selector string) (string, bool) {
	if w == nil {
		return "", false
	}
	return inspect.TextOf(w, selector)
}

// BoundsOf returns the border box of the first element matching selector in
// device pixels of the window, and false when nothing matches, the element has
// no box or w is nil. Call it on the UI goroutine.
func BoundsOf(w *oneapp.Window, selector string) (oneapp.Rect, bool) {
	if w == nil {
		return oneapp.Rect{}, false
	}
	x, y, width, height, ok := inspect.BoundsOf(w, selector)
	return oneapp.Rect{X: x, Y: y, Width: width, Height: height}, ok
}
