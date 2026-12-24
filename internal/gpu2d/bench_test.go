package gpu2d_test

import (
	"context"
	"fmt"
	"image"
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"

	"recursiveai.org/go/oneapp/internal/gpu2d"
)

// benchPage is a 960 by 720 dashboard: cards with borders, radii, shadows,
// gradients and text, the kind of frame an app draws.
func benchPage(tb testing.TB) (*onerender.Page, *onerender.DisplayList) {
	var b strings.Builder
	b.WriteString(`<div class=grid>`)
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&b, `<div class=card><h3>Card %d</h3><p>Revenue grew by %d%% since the last quarter, driven by new accounts.</p><div class=bar style="width:%d%%"></div><div class=row><button>Open</button><span class=badge>new</span></div></div>`, i+1, 10+i, 20+i*6)
	}
	b.WriteString(`</div>`)
	css := `body{margin:0;background:#fafafa;font-family:sans-serif;color:#0a0a0a}.grid{display:grid;grid-template-columns:repeat(4,1fr);gap:16px;padding:16px}
.card{padding:16px;background:#fff;border:1px solid #e5e5e5;border-radius:12px;box-shadow:0 1px 3px rgba(0,0,0,.1)}h3{margin:0 0 6px;font-size:16px}p{margin:0 0 10px;font-size:13px;color:#525252}
.bar{height:8px;border-radius:4px;background:linear-gradient(90deg,#2563eb,#7c3aed)}.row{display:flex;justify-content:space-between;margin-top:12px}button{height:30px;padding:0 12px;border:0;border-radius:6px;background:#171717;color:#fafafa}.badge{font-size:11px;background:#e5e5e5;border-radius:9px;padding:3px 8px}`
	return page(tb, b.String(), css, 960, 720, 1, nil)
}

func BenchmarkFrame(b *testing.B) {
	dev := openDevice(b)
	p, l := benchPage(b)
	ctx := context.Background()
	r, err := gpu2d.New(dev, 960, 720, gpu2d.Options{Images: p})
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close()
	// Correctness first: the GPU frame is the CPU frame.
	if err := r.Draw(ctx, l, image.Rectangle{}); err != nil {
		b.Fatal(err)
	}
	got, err := r.Read(ctx)
	if err != nil {
		b.Fatal(err)
	}
	want, _ := raster.Render(l, 960, 720, raster.Options{Images: p})
	if mean, share, _, _, _ := diff(want, got, tolBad); mean > tolMean || share > tolShare {
		b.Fatalf("GPU differs from the rasterizer: mean %.3f share %.4f", mean, share)
	}
	damage := image.Rect(300, 200, 500, 300)
	buf := make([]byte, 960*720*4)

	b.Run("full/gpu", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := r.Draw(ctx, l, image.Rectangle{}); err != nil {
				b.Fatal(err)
			}
			if err := dev.WaitIdle(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("full/gpu+readback", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := r.Draw(ctx, l, image.Rectangle{}); err != nil {
				b.Fatal(err)
			}
			if err := r.ReadRegion(ctx, image.Rect(0, 0, 960, 720), buf); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("full/cpu", func(b *testing.B) {
		b.ReportAllocs()
		img := image.NewNRGBA(image.Rect(0, 0, 960, 720))
		for b.Loop() {
			if err := raster.Draw(img, l, raster.Options{Images: p}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("damage/gpu", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := r.Draw(ctx, l, damage); err != nil {
				b.Fatal(err)
			}
			if err := dev.WaitIdle(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("damage/gpu+readback", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := r.Draw(ctx, l, damage); err != nil {
				b.Fatal(err)
			}
			if err := r.ReadRegion(ctx, damage, buf); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("damage/cpu", func(b *testing.B) {
		b.ReportAllocs()
		img := image.NewNRGBA(image.Rect(0, 0, 960, 720))
		_ = raster.Draw(img, l, raster.Options{Images: p})
		for b.Loop() {
			if err := raster.DrawRegion(img, damage, l, raster.Options{Images: p}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
