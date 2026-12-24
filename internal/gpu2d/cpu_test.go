package gpu2d_test

import (
	"context"
	"image"
	"testing"

	"recursiveai.org/go/onerender/raster"

	"recursiveai.org/go/oneapp/internal/gpu2d"
)

// A machine without a usable graphics card draws with onegpu's software
// backend. Asking for it here covers that where the other tests have a card.
func TestSoftwareBackend(t *testing.T) {
	t.Setenv("ONEGPU_BACKEND", "cpu")
	dev := openDevice(t)
	_, l := page(t, `<div>Text</div>`, `body{margin:0}div{width:60px;height:30px;background:#2563eb;border-radius:8px}`, 80, 40, 1, nil)
	r, err := gpu2d.New(dev, 80, 40, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Draw(context.Background(), l, image.Rectangle{}); err != nil {
		t.Fatal(err)
	}
	want, err := raster.Render(l, 80, 40, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	requireClose(t, mustRead(t, r), want, "software backend")
}
