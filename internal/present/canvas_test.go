package present_test

import (
	"context"
	"image"
	"image/color"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/onerender"
)

// A canvas that changes is uploaded again: both presenters show the new pixels.
func TestCanvasChangesReachThePresenters(t *testing.T) {
	d, err := native.New(native.Options{HTML: `<body style="margin:0;background:#fff"><canvas id=c width=100 height=80 style="display:block"></canvas>`,
		Page: onerender.Options{Width: 240, Height: 160, Scripting: true}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := d.Canvas("#c")
	if err != nil {
		t.Fatal(err)
	}
	for _, gpu := range []bool{false, true} {
		tg := &target{w: 240, h: 160}
		p := present.New(present.Options{CPUOptions: present.CPUOptions{Target: tg, Background: color.White, Images: d.Page()}, GPU: gpu})
		if gpu && present.StatusOf(p).Kind != present.GPU {
			p.Close()
			t.Skipf("no GPU device: %+v", present.StatusOf(p))
		}
		// The second colour keeps the size, the third changes it.
		for i, col := range []color.NRGBA{{R: 255, A: 255}, {B: 255, A: 255}, {G: 255, A: 255}} {
			if i == 2 {
				c.Resize(120, 80)
			}
			c.SetFillColor(col)
			c.FillRect(0, 0, 120, 80)
			fr, err := d.Paint()
			if err != nil {
				t.Fatal(err)
			}
			// A new presenter needs one full frame; later ones carry the
			// engine's own damage.
			if i == 0 {
				fr.Empty, fr.Full, fr.Damage = false, true, image.Rect(0, 0, 240, 160)
			}
			if err := p.Present(context.Background(), fr, 1); err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(p.Image().At(50, 40)); got != col {
				t.Errorf("gpu=%v step %d: %v, want %v", gpu, i, got, col)
			}
		}
		p.Close()
		c.Resize(100, 80)
	}
}
