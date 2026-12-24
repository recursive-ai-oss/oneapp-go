package oneapp

import (
	"slices"
	"testing"

	"recursiveai.org/go/oneplatform/event"
)

// A Dock click brings back the window hidden last, and only when none is on
// screen.
func TestReopenShowsTheWindowHiddenLast(t *testing.T) {
	for _, show := range []bool{true, false} {
		app, first := headlessPage(t, "<p>x", WithShowWindowOnReopen(show))
		second, err := app.NewWindow(WithHTML("<p>y"))
		if err != nil {
			t.Fatal(err)
		}
		var heard []bool
		remove := app.OnReopen(func(v bool) { heard = append(heard, v) })
		if err := second.Hide(); err != nil {
			t.Fatal(err)
		}
		if err := first.Hide(); err != nil {
			t.Fatal(err)
		}
		app.route(event.AppReopened{Visible: true})
		if first.Visible() || second.Visible() {
			t.Error("a window came back although one was on screen")
		}
		app.route(event.AppReopened{})
		if first.Visible() != show || second.Visible() {
			t.Errorf("show=%t: first %t, second %t", show, first.Visible(), second.Visible())
		}
		remove()
		app.route(event.AppReopened{})
		if !slices.Equal(heard, []bool{true, false}) {
			t.Errorf("heard %v", heard)
		}
	}
}
