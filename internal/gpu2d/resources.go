package gpu2d

import (
	"context"
	"fmt"
	"image"
	"math"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
)

// atlas is one RGBA8 texture that holds the rasterized leaves, packed in
// shelves. It is cleared as a whole when it fills up.
type atlas struct {
	tex          *onegpu.Texture
	size         int
	x, y, shelfH int
	entries      map[leafKey]atlasRect
	used         int // pixels allocated, for statistics
	flushes      int
}

type atlasRect struct{ x, y, w, h int }

func newAtlas(dev *onegpu.Device, size int) (*atlas, error) {
	if size <= 0 {
		size = atlasSize
	}
	if m := int(dev.Capabilities().MaxTextureSize); m > 0 && size > m {
		size = m
	}
	t, err := dev.NewTexture(onegpu.Texture2D(uint32(size), uint32(size), onegpu.FormatRgba8Unorm, onegpu.TextureSampled|onegpu.TextureCopyDst))
	if err != nil {
		return nil, fmt.Errorf("gpu2d: atlas: %w", err)
	}
	return &atlas{tex: t, size: size, entries: map[leafKey]atlasRect{}}, nil
}

// alloc reserves a w by h rectangle; ok is false when the atlas is full or
// the rectangle is too large to ever fit.
func (a *atlas) alloc(w, h int) (atlasRect, bool) {
	if w > a.size || h > a.size {
		return atlasRect{}, false
	}
	if a.x+w > a.size {
		a.y += a.shelfH
		a.x, a.shelfH = 0, 0
	}
	if a.y+h > a.size {
		return atlasRect{}, false
	}
	r := atlasRect{a.x, a.y, w, h}
	a.x += w
	if h > a.shelfH {
		a.shelfH = h
	}
	a.used += w * h
	return r, true
}

func (a *atlas) flush() {
	a.x, a.y, a.shelfH, a.used = 0, 0, 0, 0
	clear(a.entries)
	a.flushes++
}

// premul converts straight RGBA to premultiplied RGBA in a new slice.
func premul(src []byte, stride, w, h int) []byte {
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		s := src[y*stride : y*stride+w*4]
		d := out[y*w*4 : (y+1)*w*4]
		for x := 0; x < w*4; x += 4 {
			a := uint32(s[x+3])
			if a == 255 {
				copy(d[x:x+4], s[x:x+4])
				continue
			}
			d[x] = byte((uint32(s[x])*a + 127) / 255)
			d[x+1] = byte((uint32(s[x+1])*a + 127) / 255)
			d[x+2] = byte((uint32(s[x+2])*a + 127) / 255)
			d[x+3] = byte(a)
		}
	}
	return out
}

// lut is the gradient table: one row of lutWidth premultiplied colours per
// gradient.
type lut struct {
	tex  *onegpu.Texture
	rows map[uint64]int
	next int
}

func newLUT(dev *onegpu.Device) (*lut, error) {
	t, err := dev.NewTexture(onegpu.Texture2D(lutWidth, lutRows, onegpu.FormatRgba8Unorm, onegpu.TextureSampled|onegpu.TextureCopyDst))
	if err != nil {
		return nil, fmt.Errorf("gpu2d: gradient table: %w", err)
	}
	return &lut{tex: t, rows: map[uint64]int{}}, nil
}

// gradientRow returns the table row of a gradient, writing it when new. The
// domain [lo, hi] is what the row spans in gradient parameter space.
func (r *Renderer) gradientRow(ctx context.Context, g *onerender.Gradient, stops []onerender.GradientStop) (row int, lo, hi float64, ok bool) {
	if len(stops) == 0 {
		return 0, 0, 1, false
	}
	first, last := stops[0].Offset, stops[len(stops)-1].Offset
	if g.Repeating {
		lo, hi = first, last
	} else {
		lo, hi = math.Min(0, first), math.Max(1, last)
	}
	h := newFNV()
	h.f(lo)
	h.f(hi)
	for _, s := range stops {
		h.f(s.Offset)
		h.f(float64(s.Color.R))
		h.f(float64(s.Color.G))
		h.f(float64(s.Color.B))
		h.f(float64(s.Color.A))
	}
	key := h.sum()
	if row, ok := r.lut.rows[key]; ok {
		return row, lo, hi, true
	}
	if r.lut.next >= lutRows {
		return 0, 0, 0, false
	}
	row = r.lut.next
	data := make([]byte, lutWidth*4)
	seg := 0
	for i := 0; i < lutWidth; i++ {
		t := lo + (hi-lo)*float64(i)/float64(lutWidth-1)
		for seg+1 < len(stops) && stops[seg+1].Offset <= t {
			seg++
		}
		var c [4]float64
		switch {
		case t <= stops[0].Offset:
			c = premulF(stops[0].Color)
		case seg+1 >= len(stops):
			c = premulF(stops[len(stops)-1].Color)
		default:
			a, b := stops[seg], stops[seg+1]
			f := 0.0
			if b.Offset > a.Offset {
				f = (t - a.Offset) / (b.Offset - a.Offset)
			}
			ca, cb := premulF(a.Color), premulF(b.Color)
			for k := range c {
				c[k] = ca[k] + (cb[k]-ca[k])*f
			}
		}
		for k := 0; k < 4; k++ {
			data[i*4+k] = byte(math.Round(math.Max(0, math.Min(1, c[k])) * 255))
		}
	}
	if err := r.dev.WriteTexture(ctx, r.lut.tex, onegpu.TextureRegion{Y: uint32(row), Width: lutWidth, Height: 1, Depth: 1}, data); err != nil {
		return 0, 0, 0, false
	}
	r.stats.Uploads++
	r.lut.rows[key] = row
	r.lut.next++
	return row, lo, hi, true
}

func premulF(c onerender.Color) [4]float64 {
	a := float64(c.A)
	return [4]float64{float64(c.R) * a, float64(c.G) * a, float64(c.B) * a, a}
}

// imageTex is the texture of one image handle.
type imageTex struct {
	tex  *onegpu.Texture
	w, h int
	ver  uint32 // the version of the pixels it holds
}

// imageTexture returns the texture of an image, uploading its pixels the
// first time and again when their version changes, as a canvas's does.
func (r *Renderer) imageTexture(ctx context.Context, h onerender.ImageHandle, ver uint32) (*imageTex, bool) {
	old, have := r.images[h]
	if have && old.ver == ver {
		return old, true
	}
	if r.opt.Images == nil {
		return nil, false
	}
	w, hh, pix, ok := r.opt.Images.ImagePixels(h)
	if !ok || w < 1 || hh < 1 || len(pix) < w*hh*4 {
		r.InvalidateImage(h)
		return nil, false
	}
	if have && old.w == w && old.h == hh {
		if err := r.dev.WriteTexture(ctx, old.tex, old.tex.Level(0, 0), premul(pix, w*4, w, hh)); err != nil {
			r.InvalidateImage(h)
			return nil, false
		}
		r.stats.Uploads++
		old.ver = ver
		return old, true
	}
	r.InvalidateImage(h)
	if m := int(r.dev.Capabilities().MaxTextureSize); m > 0 && (w > m || hh > m) {
		return nil, false
	}
	t, err := r.dev.NewTexture(onegpu.Texture2D(uint32(w), uint32(hh), onegpu.FormatRgba8Unorm, onegpu.TextureSampled|onegpu.TextureCopyDst))
	if err != nil {
		return nil, false
	}
	if err := r.dev.WriteTexture(ctx, t, t.Level(0, 0), premul(pix, w*4, w, hh)); err != nil {
		t.Close()
		return nil, false
	}
	r.stats.Uploads++
	it := &imageTex{tex: t, w: w, h: hh, ver: ver}
	r.images[h] = it
	return it, true
}

// writeRegion uploads a straight-alpha NRGBA sub-image as premultiplied
// texels.
func (r *Renderer) writeRegion(ctx context.Context, t *onegpu.Texture, x, y int, img *image.NRGBA) error {
	b := img.Bounds()
	data := premul(img.Pix[(b.Min.Y-img.Rect.Min.Y)*img.Stride+(b.Min.X-img.Rect.Min.X)*4:], img.Stride, b.Dx(), b.Dy())
	r.stats.Uploads++
	return r.dev.WriteTexture(ctx, t, onegpu.TextureRegion{X: uint32(x), Y: uint32(y), Width: uint32(b.Dx()), Height: uint32(b.Dy()), Depth: 1}, data)
}

// fnv is a 64-bit FNV-1a hash of numbers.
type fnv uint64

func newFNV() *fnv { h := fnv(14695981039346656037); return &h }

func (h *fnv) u64(v uint64) {
	x := uint64(*h)
	for i := 0; i < 8; i++ {
		x = (x ^ (v & 0xff)) * 1099511628211
		v >>= 8
	}
	*h = fnv(x)
}
func (h *fnv) f(v float64) { h.u64(math.Float64bits(v)) }
func (h *fnv) sum() uint64 { return uint64(*h) }
