package native_test

import (
	"slices"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// listening is a button plus listeners on the window and the document.
type listening struct {
	oneui.Base
	btn  changeset.NodeID
	got  []string
	stop oneui.Listener
}

func (c *listening) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	c.btn = ctx.CreateElement("button")
	ctx.Insert(parent, c.btn, before)
	c.Adopt(c.btn)
	c.stop = ctx.AddListener(oneui.WindowNode, "keydown", func(e *oneui.Event) { c.got = append(c.got, "window keydown "+e.Key) })
	ctx.AddListener(oneui.DocumentNode, "keydown", func(e *oneui.Event) { c.got = append(c.got, "document keydown "+e.Key) })
	ctx.AddListener(oneui.WindowNode, "resize", func(e *oneui.Event) {
		if e.InnerWidth == 300 && e.InnerHeight == 200 {
			c.got = append(c.got, "resize")
		}
	})
	ctx.AddListener(oneui.DocumentNode, "visibilitychange", func(e *oneui.Event) {
		if e.Hidden {
			c.got = append(c.got, "hidden")
		}
	})
}

func (c *listening) Update(uint64) {}

func TestWindowAndDocumentListeners(t *testing.T) {
	d, err := native.New(native.Options{Page: onerender.Options{Width: 300, Height: 200, DevicePixelRatio: 1}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { t.Error(e) }))
	c := &listening{}
	if err := ctx.Mount(c); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	// An event of an element bubbles to the document and then the window.
	d.Dispatch(d.PageID(c.btn), &onerender.Event{Type: "keydown", Key: "a", Bubbles: true})
	d.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "resize"})
	d.Dispatch(onerender.NodeDocument, &onerender.Event{Type: "visibilitychange", Bubbles: true, Data: "hidden"})
	want := []string{"document keydown a", "window keydown a", "resize", "hidden"}
	if !slices.Equal(c.got, want) {
		t.Fatalf("got %q, want %q", c.got, want)
	}
	c.got = nil
	c.stop.Remove()
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	d.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "keydown", Key: "b"})
	if len(c.got) != 0 {
		t.Fatalf("a removed listener still runs: %q", c.got)
	}
}
