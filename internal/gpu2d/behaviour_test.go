package gpu2d_test

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"

	"recursiveai.org/go/oneapp/internal/gpu2d"
)

func mustDraw(t testing.TB, r *gpu2d.Renderer, l *onerender.DisplayList, region image.Rectangle) {
	t.Helper()
	if err := r.Draw(context.Background(), l, region); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t testing.TB, r *gpu2d.Renderer) *image.NRGBA {
	t.Helper()
	img, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func requireClose(t testing.TB, got, want *image.NRGBA, what string) {
	t.Helper()
	mean, share, worst, x, y := diff(want, got, tolBad)
	if mean > tolMean || share > tolShare {
		t.Errorf("%s: mean %.3f share %.4f worst %d at %d,%d", what, mean, share, worst, x, y)
	}
}

// A damage redraw touches the region and nothing else, and the region equals
// what a full draw gives.
func TestDamageRegion(t *testing.T) {
	dev := openDevice(t)
	htmlA := `<div class=a></div><div class=b></div><div class=c>Text</div>`
	css := func(color string) string {
		return `body{margin:0;font-family:sans-serif}div{position:absolute}.a{left:10px;top:10px;width:120px;height:80px;background:` + color + `;border-radius:16px;box-shadow:0 4px 10px rgba(0,0,0,.3)}
.b{left:150px;top:20px;width:100px;height:100px;background:#2563eb;opacity:.6}.c{left:20px;top:120px;font-size:24px}`
	}
	pa, la := page(t, htmlA, css("#e11d48"), 300, 200, 1, nil)
	pb, lb := page(t, htmlA, css("#16a34a"), 300, 200, 1, nil)
	_, _ = pa, pb
	r, err := gpu2d.New(dev, 300, 200, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mustDraw(t, r, la, image.Rectangle{})
	first := mustRead(t, r)

	region := image.Rect(0, 0, 140, 110)
	mustDraw(t, r, lb, region)
	got := mustRead(t, r)
	wantB, _ := raster.Render(lb, 300, 200, raster.Options{})
	wantA, _ := raster.Render(la, 300, 200, raster.Options{})

	inside := func(img *image.NRGBA) *image.NRGBA { return img.SubImage(region).(*image.NRGBA) }
	requireClose(t, inside(got), inside(wantB), "region shows the new list")
	// Outside the region the old frame stays: compare the strip to the right and the strip below.
	for _, rc := range []image.Rectangle{image.Rect(140, 0, 300, 200), image.Rect(0, 110, 300, 200)} {
		requireClose(t, got.SubImage(rc).(*image.NRGBA), wantA.SubImage(rc).(*image.NRGBA), fmt.Sprintf("outside %v keeps the old frame", rc))
		requireClose(t, got.SubImage(rc).(*image.NRGBA), first.SubImage(rc).(*image.NRGBA), fmt.Sprintf("outside %v is untouched", rc))
	}
	// A region cutting through a layer (the faded box) matches a full redraw of the same list.
	mustDraw(t, r, lb, image.Rect(200, 60, 280, 140))
	requireClose(t, mustRead(t, r).SubImage(image.Rect(200, 60, 280, 140)).(*image.NRGBA), wantB.SubImage(image.Rect(200, 60, 280, 140)).(*image.NRGBA), "region through a layer")
	if st := r.Stats(); st.Instances == 0 {
		t.Errorf("stats: %+v", st)
	}
}

// A lost device is an error that matches onegpu.ErrDeviceLost, not a hang or a panic.
func TestDeviceLoss(t *testing.T) {
	dev := openDevice(t)
	_, l := page(t, `<div style="width:50px;height:50px;background:red"></div>`, "", 100, 100, 1, nil)
	r, err := gpu2d.New(dev, 100, 100, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mustDraw(t, r, l, image.Rectangle{})
	dev.SimulateLoss()
	err = r.Draw(context.Background(), l, image.Rectangle{})
	if !errors.Is(err, onegpu.ErrDeviceLost) {
		t.Fatalf("Draw on a lost device: %v", err)
	}
}

// When the atlas is too small for a frame, it is cleared and the frame drawn
// again; the picture stays right.
func TestAtlasFlush(t *testing.T) {
	dev := openDevice(t)
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, `<p>Line %d</p>`, i)
	}
	p, l := page(t, b.String(), `body{margin:4px;font:13px sans-serif;columns:3}p{margin:2px 0;break-inside:avoid}`, 400, 700, 1, nil)
	r, err := gpu2d.New(dev, 400, 700, gpu2d.Options{AtlasSize: 256, Images: p})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mustDraw(t, r, l, image.Rectangle{})
	want, _ := raster.Render(l, 400, 700, raster.Options{Images: p})
	requireClose(t, mustRead(t, r), want, "small atlas")
	if st := r.Stats(); st.Restarts == 0 {
		t.Errorf("the atlas never filled: %+v", st)
	}
}

// More distinct gradients than the table holds are drawn through the CPU
// rasterizer; the picture stays right.
func TestGradientTableOverflow(t *testing.T) {
	dev := openDevice(t)
	l := onerender.NewDisplayList()
	const n = 300
	for i := 0; i < n; i++ {
		g, err := l.AddGradient(onerender.Gradient{Kind: onerender.PaintLinear, From: [2]float64{0, 0}, To: [2]float64{10, 0}}, []onerender.GradientStop{
			{Offset: 0, Color: onerender.Color{R: float32(i) / n, G: 0.2, B: 0.5, A: 1}},
			{Offset: 1, Color: onerender.Color{R: 0.1, G: float32(i) / n, B: 0.9, A: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		x, y := float64(i%20*12), float64(i/20*12)
		if err := l.PushTransform(onerender.ItemID(2*i+1), onerender.Matrix{1, 0, 0, 1, x, y}); err != nil {
			t.Fatal(err)
		}
		if err := l.FillRect(onerender.ItemID(1000+i), onerender.Rect{W: 10, H: 10}, g); err != nil {
			t.Fatal(err)
		}
		if err := l.PopTransform(); err != nil {
			t.Fatal(err)
		}
	}
	r, err := gpu2d.New(dev, 240, 190, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mustDraw(t, r, l, image.Rectangle{})
	want, _ := raster.Render(l, 240, 190, raster.Options{})
	requireClose(t, mustRead(t, r), want, "300 gradients")
	// Drawing again reuses what is there.
	mustDraw(t, r, l, image.Rectangle{})
	requireClose(t, mustRead(t, r), want, "300 gradients again")
}

// Two renderers share one device, and a resize keeps drawing.
func TestSharedDeviceAndResize(t *testing.T) {
	dev := openDevice(t)
	_, l := page(t, `<div style="width:80px;height:40px;background:#7c3aed;border-radius:8px"></div><p>Hi</p>`, `body{margin:0;font-family:sans-serif}`, 160, 100, 1, nil)
	a, err := gpu2d.New(dev, 160, 100, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := gpu2d.New(dev, 160, 100, gpu2d.Options{Background: color.NRGBA{0, 0, 0, 255}})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	mustDraw(t, a, l, image.Rectangle{})
	mustDraw(t, b, l, image.Rectangle{})
	wa, _ := raster.Render(l, 160, 100, raster.Options{})
	wb, _ := raster.Render(l, 160, 100, raster.Options{Background: color.Black})
	requireClose(t, mustRead(t, a), wa, "first renderer")
	requireClose(t, mustRead(t, b), wb, "second renderer, black background")
	if err := a.Resize(200, 120); err != nil {
		t.Fatal(err)
	}
	mustDraw(t, a, l, image.Rectangle{})
	wa2, _ := raster.Render(l, 200, 120, raster.Options{})
	requireClose(t, mustRead(t, a), wa2, "after resize")
}

// A list with an open scope is refused with an error.
func TestOpenScopeRefused(t *testing.T) {
	dev := openDevice(t)
	l := onerender.NewDisplayList()
	_ = l.PushClipRect(1, onerender.Rect{W: 10, H: 10})
	r, err := gpu2d.New(dev, 32, 32, gpu2d.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Draw(context.Background(), l, image.Rectangle{}); err == nil {
		t.Fatal("Draw accepted a list with an open scope")
	}
}
