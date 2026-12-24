package native_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

func htmlDoc(t *testing.T, html string) *native.Document {
	t.Helper()
	d, err := native.New(native.Options{HTML: html, Page: onerender.Options{Width: 300, Height: 200, DevicePixelRatio: 1},
		OnError: func(e error) { t.Error(e) }})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func text(t *testing.T, d *native.Document, sel string) string {
	t.Helper()
	n, err := d.Ref().Query(sel)
	if err != nil || n == nil {
		t.Fatal(sel, err)
	}
	return n.TextContent()
}

// The dialog's open attribute is the page's to change on Escape, the toggle
// and close events arrive when the rendering is updated, and a handler that
// writes several times during one event leaves only its latest text.
func TestModalDialogClosesOnEscape(t *testing.T) {
	d := htmlDoc(t, `<!DOCTYPE html><body><dialog id="d"><input></dialog><p id="log"></p></body>`)
	dlg, _ := d.Find("#d")
	log, _ := d.Find("#log")
	var seen []string
	for _, typ := range []string{"toggle", "cancel", "close"} {
		d.On(dlg, typ, func(e *changeset.Event) {
			seen = append(seen, e.Type)
			if err := d.SetTextContent(log, strings.Join(seen, " ")); err != nil {
				t.Error(err)
			}
		})
	}
	if err := d.ShowModal(dlg); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Ref().Node(dlg).Attributes()["open"]; !ok {
		t.Fatal("the shown dialog has no open attribute")
	}
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	k := onerender.KeyInput{Key: "Escape", Code: "Escape"}
	d.Key(k, true)
	d.Key(k, false)
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	if _, ok := d.Ref().Node(dlg).Attributes()["open"]; ok {
		t.Error("Escape left the dialog open")
	}
	if got, want := text(t, d, "#log"), "toggle cancel close toggle"; got != want && got != "toggle cancel toggle close" {
		t.Errorf("log %q", got)
	}
}

// A component mounted in a page that has HTML of its own numbers its nodes
// from the same start as the page did.
func TestMountBesideHTML(t *testing.T) {
	d := htmlDoc(t, `<!DOCTYPE html><body><p id="own">page</p></body>`)
	ctx := oneui.New(d.Sink(), oneui.WithErrorHandler(func(e error) { t.Error(e) }))
	if err := ctx.Mount(&counter{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	b, _ := d.Find("#b")
	r, ok := d.BoundingClientRect(b)
	if !ok {
		t.Fatal("no box")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	d.Pointer(onerender.PointerDown, x, y, 0, 0, false)
	d.Pointer(onerender.PointerUp, x, y, 0, 0, false)
	if got := text(t, d, "#b"); !strings.Contains(got, "1 times") {
		t.Errorf("button %q", got)
	}
	if got := text(t, d, "#own"); got != "page" {
		t.Errorf("the page's own text %q", got)
	}
}

// Two writes to an empty element during one event: the second cannot see the
// first in the page, and must not add to it.
func TestTextSetTwiceInOneEvent(t *testing.T) {
	d := htmlDoc(t, `<!DOCTYPE html><body><p id="log"></p></body>`)
	log, _ := d.Find("#log")
	d.On(log, "ping", func(*changeset.Event) {
		for _, s := range []string{"one", "one two"} {
			if err := d.SetTextContent(log, s); err != nil {
				t.Error(err)
			}
		}
	})
	if err := d.RaiseEvent(log, "ping", "", false); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d, "#log"); got != "one two" {
		t.Errorf("log %q", got)
	}
}
