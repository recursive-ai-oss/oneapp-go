package native_test

import (
	"errors"
	"image/color"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

func TestPageCanvas(t *testing.T) {
	d, err := native.New(native.Options{HTML: `<body><canvas id=c width=200 height=120></canvas><canvas id=d></canvas><div id=x></div>`,
		Page: onerender.Options{Width: 400, Height: 300, Scripting: true}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.Canvas("#c")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := d.Canvas("#c"); again != c || c.Width() != 200 || c.Height() != 120 {
		t.Fatal("not the element's context")
	}
	if def, _ := d.Canvas("#d"); def.Width() != 300 || def.Height() != 150 {
		t.Error("default size")
	}
	if _, err := d.Canvas("#x"); !errors.Is(err, native.ErrNotCanvas) {
		t.Error(err)
	}
	d.TakeDirty()
	c.SetFillColor(color.White)
	c.FillRect(0, 0, 10, 10)
	if !d.TakeDirty() {
		t.Error("drawing did not mark the page")
	}
	// The page shows the bitmap, and each later change to it.
	shown := func() color.NRGBA {
		fr, err := d.Paint()
		if err != nil {
			t.Fatal(err)
		}
		img, err := raster.Render(fr.List, 400, 300, raster.Options{Images: d.Page()})
		if err != nil {
			t.Fatal(err)
		}
		cid, _ := d.Find("#c")
		r, _ := d.Page().BoundingClientRect(d.PageID(cid))
		return color.NRGBAModel.Convert(img.At(int(r.X)+5, int(r.Y)+5)).(color.NRGBA)
	}
	if got := shown(); got != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("shown %v", got)
	}
	c.SetFillColor(color.NRGBA{R: 255, A: 255})
	c.FillRect(0, 0, 10, 10)
	if got := shown(); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("after drawing again %v", got)
	}
	// A size written by the page clears the bitmap.
	id, _ := d.Find("#c")
	if err := d.SetAttribute(id, "width", "100"); err != nil {
		t.Fatal(err)
	}
	if c.Width() != 100 || c.Image().NRGBAAt(5, 5).A != 0 {
		t.Errorf("after width: %d, %v", c.Width(), c.Image().NRGBAAt(5, 5))
	}
	// And Resize gives the element its new size.
	c.Resize(50, 60)
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	if r, ok := d.Page().BoundingClientRect(d.PageID(id)); !ok || r.W != 50 || r.H != 60 {
		t.Errorf("element box %v", r)
	}
}
