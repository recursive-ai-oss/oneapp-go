package gallery_test

import (
	"testing"

	"recursiveai.org/go/oneapp/docs/gallery"
	"recursiveai.org/go/oneapp/oneapptest"
	"recursiveai.org/go/oneui"
)

func TestShelf(t *testing.T) {
	library := &gallery.Library{}
	app := oneapptest.New(t, func() oneui.Component { return &gallery.Shelf{Library: library} })
	library.Add("Emma")
	app.Settle()
	if got := app.Text("li"); got != "Emma" {
		t.Errorf("li = %q", got)
	}
}

func TestProfile(t *testing.T) {
	app := oneapptest.New(t, func() oneui.Component { return gallery.NewProfile() })
	app.Type("#name", "Ada")
	app.Click("#role")
	app.Press("ArrowDown")
	app.Press("Enter")
	app.Click("#ask")
	app.Click("#yes")
	if got := app.Text("#saved"); got != "Saved Ada member" && got != "Saved Ada admin" {
		t.Errorf("saved = %q", got)
	}
}

func TestDropBoxAndThemed(t *testing.T) {
	oneapptest.New(t, func() oneui.Component { return &gallery.DropBox{} })
	oneapptest.New(t, func() oneui.Component { return &gallery.Themed{} })
}
