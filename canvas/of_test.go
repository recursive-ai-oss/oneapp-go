package canvas_test

import (
	"context"
	"errors"
	"image/color"
	"testing"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/canvas"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// drawing is what the template <canvas ref="{Surface}" width="20" height="20">
// compiles to, drawing once mounted.
type drawing struct {
	oneui.Base
	Surface oneui.ElementRef
	err     error
	ctx     *canvas.Context
}

func (d *drawing) Build(parent, before changeset.NodeID) {
	c := d.Context()
	n := c.CreateElement("canvas")
	c.SetAttribute(n, "width", "20")
	c.SetAttribute(n, "height", "20")
	d.Surface.Bind(c, n)
	c.Insert(parent, n, before)
	d.Adopt(n)
}

func (d *drawing) Update(uint64) {}

func (d *drawing) OnMounted() {
	if d.ctx, d.err = canvas.Of(d.Context(), &d.Surface); d.err == nil {
		d.ctx.SetFillColor(color.White)
		d.ctx.FillRect(0, 0, 20, 20)
	}
}

func TestOfInAWindow(t *testing.T) {
	for name, opts := range map[string][]oneapp.Option{
		"alone":       nil,
		"beside HTML": {oneapp.WithHTML("<p>before</p>")},
	} {
		d := &drawing{}
		app, err := oneapp.New(append(opts, oneapp.WithHeadless(true), oneapp.WithID("org.example.of"),
			oneapp.WithRoot(func() oneui.Component { return d }))...)
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		if d.err != nil || d.ctx == nil {
			t.Fatalf("%s: %v", name, d.err)
		}
		if again, err := canvas.Of(d.Context(), &d.Surface); err != nil || again != d.ctx || d.ctx.Width() != 20 || d.ctx.Image().NRGBAAt(5, 5).A != 255 {
			t.Errorf("%s: not the element's context: %v", name, err)
		}
		if _, err := canvas.Of(d.Context(), &oneui.ElementRef{}); !errors.Is(err, canvas.ErrNotCanvas) {
			t.Errorf("%s: unbound: %v", name, err)
		}
		app.Close()
	}
}
