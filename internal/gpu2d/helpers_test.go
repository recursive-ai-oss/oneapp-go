package gpu2d_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
)

// openDevice opens the device the tests draw on. GPU2D_ADAPTER selects the
// kind of adapter: "software" (a Vulkan software rasterizer such as lavapipe),
// "discrete", or empty for whatever onegpu picks; ONEGPU_BACKEND still
// applies.
func openDevice(t testing.TB) *onegpu.Device {
	t.Helper()
	var opts []onegpu.Option
	switch os.Getenv("GPU2D_ADAPTER") {
	case "software":
		opts = append(opts, onegpu.WithAdapterKind(onegpu.AdapterSoftware))
	case "discrete":
		opts = append(opts, onegpu.WithAdapterKind(onegpu.AdapterDiscrete))
	}
	dev, err := onegpu.Open(context.Background(), opts...)
	if err != nil {
		t.Skipf("no device: %v", err)
	}
	t.Cleanup(func() { dev.Close() })
	return dev
}

// page lays out html and css in a w by h viewport and paints it.
func page(t testing.TB, html, css string, w, h, dpr float64, imgs map[string]image.Image) (*onerender.Page, *onerender.DisplayList) {
	t.Helper()
	if css != "" {
		html += "<style>" + strings.ReplaceAll(css, "</", `<\/`) + "</style>"
	}
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: w, Height: h, DevicePixelRatio: dpr, Fonts: onerender.NewRegisteredFonts(), Images: imgs})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	return p, l
}

// diff compares two images of one size: the mean absolute channel difference
// and the share of pixels whose largest channel difference exceeds bad.
func diff(a, b *image.NRGBA, bad int) (mean, share float64, worst int, wx, wy int) {
	n := a.Rect.Dx() * a.Rect.Dy()
	var sum float64
	over := 0
	for y := 0; y < a.Rect.Dy(); y++ {
		for x := 0; x < a.Rect.Dx(); x++ {
			pa, pb := a.Pix[y*a.Stride+x*4:], b.Pix[y*b.Stride+x*4:]
			m := 0
			for k := 0; k < 3; k++ {
				d := int(pa[k]) - int(pb[k])
				if d < 0 {
					d = -d
				}
				sum += float64(d)
				if d > m {
					m = d
				}
			}
			if m > bad {
				over++
			}
			if m > worst {
				worst, wx, wy = m, x, y
			}
		}
	}
	return sum / float64(3*n), float64(over) / float64(n), worst, wx, wy
}

func savePNG(t testing.TB, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// testImage is a small picture with edges, gradients and transparency.
func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), uint8((x + y) * 255 / (w + h)), 255}
			if (x/8+y/8)%2 == 0 {
				c = color.NRGBA{255 - c.R, 255 - c.G, 40, 255}
			}
			if x > w*3/4 && y < h/4 {
				c.A = 100
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
