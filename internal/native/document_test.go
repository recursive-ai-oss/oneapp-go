package native_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// counter is a hand-written component: one button whose text counts clicks.
type counter struct {
	oneui.Base
	n    int
	btn  changeset.NodeID
	text changeset.NodeID
}

func (c *counter) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	c.btn = ctx.CreateElement("button")
	ctx.SetAttribute(c.btn, "id", "b")
	c.text = ctx.CreateText("Clicked 0 times")
	ctx.Insert(c.btn, c.text, 0)
	ctx.AddListener(c.btn, "click", func(*oneui.Event) { c.n++; c.Invalidate(1) })
	ctx.Insert(parent, c.btn, before)
	c.Adopt(c.btn)
}

func (c *counter) Update(dirty uint64) {
	c.Context().SetText(c.text, "Clicked "+string(rune('0'+c.n))+" times")
}

func TestClickUpdatesText(t *testing.T) {
	d, err := native.New(native.Options{Page: onerender.Options{Width: 300, Height: 200, DevicePixelRatio: 1}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { t.Error(e) }))
	if err := ctx.Mount(&counter{}); err != nil {
		t.Fatal(err)
	}
	f, err := d.Paint()
	if err != nil || !f.Full {
		t.Fatal(err, f.Full)
	}
	n, _ := d.Ref().Query("#b")
	r, ok := d.BoundingClientRect(n.ID())
	if !ok {
		t.Fatal("no box")
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	d.Pointer(onerender.PointerMove, x, y, 0, 0, false)
	d.Pointer(onerender.PointerDown, x, y, 0, 0, false)
	d.Pointer(onerender.PointerUp, x, y, 0, 0, false)
	if got := d.Ref().Node(n.ID()).TextContent(); !strings.Contains(got, "1 times") {
		t.Fatalf("text %q", got)
	}
	f, err = d.Paint()
	if err != nil || f.Empty || f.Full {
		t.Fatalf("damage after click: %+v %v", f.Damage, err)
	}
	t.Log("damage", f.Damage)
	if err := ctx.Err(); err != nil {
		t.Fatal(err)
	}
}
