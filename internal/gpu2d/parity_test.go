package gpu2d_test

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onerender/raster"

	"recursiveai.org/go/oneapp/internal/gpu2d"
)

// Tolerance of the parity tests: the GPU draws anti-aliased edges that do not
// fall on the pixel grid (rounded corners, rotated content) by distance
// instead of exact area, so a few edge pixels differ by a few levels. Flat
// areas must match to the level.
const (
	tolMean  = 0.35  // mean absolute channel difference, in levels of 255
	tolShare = 0.004 // share of pixels differing by more than tolBad
	tolBad   = 24
)

type parityCase struct {
	name string
	html string
	css  string
	w, h float64
	dpr  float64
	// native names item kinds the case must draw without the CPU patch.
	noPatch bool
	// mean and share override the defaults for cases with heavy resampling.
	mean, share float64
}

// runParity draws c with the CPU rasterizer and with the GPU and compares them.
func runParity(t *testing.T, dev *onegpuDevice, c parityCase) {
	t.Helper()
	dpr := c.dpr
	if dpr == 0 {
		dpr = 1
	}
	imgs := map[string]image.Image{"pic": testImage(48, 32), "big": testImage(400, 300), "tiny": testImage(4, 4)}
	p, l := page(t, c.html, c.css, c.w, c.h, dpr, imgs)
	w, h := int(c.w*dpr), int(c.h*dpr)
	ro := raster.Options{DevicePixelRatio: dpr, Images: p}
	want, err := raster.Render(l, w, h, ro)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gpu2d.New(dev.d, w, h, gpu2d.Options{DevicePixelRatio: dpr, Images: p})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx := context.Background()
	if err := r.Draw(ctx, l, image.Rectangle{}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	st := r.Stats()
	mean, share, worst, wx, wy := diff(want, got, tolBad)
	tm, ts := tolMean, tolShare
	if c.mean > 0 {
		tm = c.mean
	}
	if c.share > 0 {
		ts = c.share
	}
	t.Logf("%s: mean %.3f, share>%d %.4f, worst %d at %d,%d; %d quads, %d batches, %d leaves, %d patches", c.name, mean, tolBad, share, worst, wx, wy, st.Instances, st.Batches, st.Leaves, st.Patched)
	if dir := os.Getenv("GPU2D_OUT"); dir != "" {
		savePNG(t, filepath.Join(dir, c.name+"-cpu.png"), want)
		savePNG(t, filepath.Join(dir, c.name+"-gpu.png"), got)
	}
	if mean > tm || share > ts {
		t.Errorf("%s: GPU differs from the CPU rasterizer: mean %.3f (limit %.2f), share %.4f (limit %.4f), worst %d at %d,%d", c.name, mean, tm, share, ts, worst, wx, wy)
	}
	if c.noPatch && st.Patched > 0 {
		t.Errorf("%s: %d regions went to the CPU rasterizer", c.name, st.Patched)
	}
}

func TestParity(t *testing.T) {
	dev := &onegpuDevice{d: openDevice(t)}
	for _, c := range corpus {
		t.Run(c.name, func(t *testing.T) { runParity(t, dev, c) })
	}
}
