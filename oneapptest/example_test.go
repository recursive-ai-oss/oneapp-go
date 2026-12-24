package oneapptest_test

import (
	"testing"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/oneapptest"
)

func TestClickTypeText(t *testing.T) {
	app := oneapptest.New(t, nil, oneapp.WithHTML(`<input id="name" value="ab"><p id="out">none</p><button id="b">Go</button><button id="gone" hidden>x</button>`))
	app.Type("#name", "cd")
	if got := app.Text("#name"); got != "abcd" {
		t.Errorf("field %q", got)
	}
	app.Press("Backspace")
	if got := app.Text("#name"); got != "abc" {
		t.Errorf("field after Backspace %q", got)
	}
	app.Click("#b")
	if got := app.Text("#out"); got != "none" {
		t.Errorf("text %q", got)
	}
	if r, ok := oneapptest.BoundsOf(app.Main(), "#b"); !ok || r.Width <= 0 {
		t.Errorf("bounds %v %v", r, ok)
	}
	if len(app.Notifications()) != 0 {
		t.Error("a notification nobody sent")
	}
}
