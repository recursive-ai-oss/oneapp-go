package gpu2d

import (
	"image"
	"image/color"
	"math"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// leafKey identifies one rasterized leaf in the atlas: the item's own payload,
// the scale it was drawn at and where its origin falls inside a device pixel.
type leafKey struct {
	kind    onerender.ItemKind
	content uint64
	scale   uint64
	ox, oy  int32
}

// leaf draws one painting item.
func (f *frame) leaf(i int, it *onerender.Item) {
	switch it.Kind {
	case onerender.ItemFillRect:
		f.fill(it, it.Rect, onerender.Radii{})
	case onerender.ItemFillRoundedRect:
		rc, ra := it.Rect, it.Radii
		// An opaque border covers the edge, so the fill stops short of it.
		if d := it.Bleed; d > 0 && rc.W > 2*d && rc.H > 2*d {
			rc = onerender.Rect{X: rc.X + d, Y: rc.Y + d, W: rc.W - 2*d, H: rc.H - 2*d}
			for k := 0; k < 8; k += 2 {
				if rx, ry := ra[k]-d, ra[k+1]-d; rx > 0 && ry > 0 {
					ra[k], ra[k+1] = rx, ry
				} else {
					ra[k], ra[k+1] = 0, 0
				}
			}
		}
		f.fill(it, rc, ra)
	case onerender.ItemBorder:
		if !f.ring(i, it) {
			f.cached(i, it)
		}
	case onerender.ItemImage:
		f.image(i, it)
	default: // paths, shadows, glyph runs, SVG
		f.cached(i, it)
	}
}

// geometry fills the fields every kind shares: the quad that covers rc and
// the margin around it, the shape, the matrix and the pixel size in local
// units.
func (f *frame) geometry(in *instance, rc onerender.Rect, ra onerender.Radii, kind int) bool {
	m := f.cur.m
	det := m[0]*m[3] - m[1]*m[2]
	sc := math.Sqrt(math.Abs(det))
	if !(sc > 1e-9) || !(rc.W > 0 && rc.H > 0) {
		return false
	}
	aa := 1 / sc
	in.quad = f4(rc.X-aa, rc.Y-aa, rc.X+rc.W+aa, rc.Y+rc.H+aa)
	in.rect = f4(rc.X, rc.Y, rc.W, rc.H)
	in.m0 = f4(m[0], m[1], m[2], m[3])
	in.m1 = f4(m[4], m[5], aa, float64(kind))
	in.rx = f4(ra[0], ra[2], ra[4], ra[6])
	in.ry = f4(ra[1], ra[3], ra[5], ra[7])
	return true
}

func premulColor(c onerender.Color) [4]float32 {
	a := c.A
	return [4]float32{c.R * a, c.G * a, c.B * a, a}
}

// fill draws a rounded rectangle with the item's paint.
func (f *frame) fill(it *onerender.Item, rc onerender.Rect, ra onerender.Radii) {
	var in instance
	if !f.geometry(&in, rc, ra, kindFill) {
		return
	}
	p := it.Paint
	if p.Kind == onerender.PaintSolid {
		if !(p.Color.A > 0) {
			return
		}
		in.color = premulColor(p.Color)
	} else {
		g, stops := f.l.GradientOf(p.Gradient)
		if g == nil || len(stops) == 0 {
			return
		}
		if c, solid := degenerateGradient(g, stops); solid {
			if !(c[3] > 0) {
				return
			}
			in.color = [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3])}
		} else {
			row, lo, hi, ok := f.r.gradientRow(f.ctx, g, stops)
			if !ok {
				f.restart = true
				return
			}
			in.p0 = f4(g.From[0], g.From[1], g.To[0], g.To[1])
			rep := 0.0
			if g.Repeating {
				rep = 1
			}
			in.p1 = f4(float64(g.Kind), float64(row), lo, hi)
			in.p2 = f4(g.Angle, rep, 0, 0)
		}
	}
	f.add(in, f.cur.clip, texRef{}, false)
}

// degenerateGradient reports the single colour (premultiplied) a gradient
// paints everywhere when it has no usable geometry.
func degenerateGradient(g *onerender.Gradient, st []onerender.GradientStop) ([4]float64, bool) {
	last := premulF(st[len(st)-1].Color)
	avg := func() [4]float64 {
		var s [4]float64
		for _, c := range st {
			pc := premulF(c.Color)
			for k := range s {
				s[k] += pc[k]
			}
		}
		for k := range s {
			s[k] /= float64(len(st))
		}
		return s
	}
	switch g.Kind {
	case onerender.PaintLinear:
		dx, dy := g.To[0]-g.From[0], g.To[1]-g.From[1]
		if dx*dx+dy*dy == 0 {
			return last, true
		}
	case onerender.PaintRadial:
		if g.To[0] == 0 || g.To[1] == 0 {
			if g.Repeating {
				return avg(), true
			}
			return last, true
		}
	}
	if g.Repeating && !(st[len(st)-1].Offset-st[0].Offset > 0) {
		return avg(), true
	}
	return [4]float64{}, false
}

// ring draws a border whose sides are one solid colour, as the area between
// two rounded rectangles. Mixed colours and styles are left to the cache.
func (f *frame) ring(i int, it *onerender.Item) bool {
	b := f.l.BorderOf(i)
	if b == nil {
		return false
	}
	var c onerender.Color
	have := false
	var w [4]float64
	for k, s := range b.Sides {
		if !(s.Width > 0) {
			continue
		}
		if s.Style != onerender.BorderSolid {
			return false
		}
		if have && s.Color != c {
			return false
		}
		c, have, w[k] = s.Color, true, s.Width
	}
	if !have {
		return true
	}
	if !(c.A > 0) {
		return true
	}
	rc, ra := it.Rect, it.Radii
	var in instance
	in.color = premulColor(c)
	// Top, right, bottom, left.
	ix0, iy0, ix1, iy1 := rc.X+w[3], rc.Y+w[0], rc.X+rc.W-w[1], rc.Y+rc.H-w[2]
	if !(ix1 > ix0 && iy1 > iy0) {
		if !f.geometry(&in, rc, ra, kindFill) {
			return true
		}
		f.add(in, f.cur.clip, texRef{}, false)
		return true
	}
	if !f.geometry(&in, rc, ra, kindRing) {
		return true
	}
	sub := func(v, d float64) float64 { return math.Max(0, v-d) }
	in.p0 = f4(ix0, iy0, ix1-ix0, iy1-iy0)
	in.p3 = f4(sub(ra[0], w[3]), sub(ra[2], w[1]), sub(ra[4], w[1]), sub(ra[6], w[3]))
	in.p2 = f4(sub(ra[1], w[0]), sub(ra[3], w[0]), sub(ra[5], w[2]), sub(ra[7], w[2]))
	f.add(in, f.cur.clip, texRef{}, false)
	return true
}

// image draws an image item with the texture of its handle, or leaves it to
// the cache when the CPU rasterizer resamples it (shrinking by two or more
// averages whole blocks first, which the shader's bilinear filter does not).
func (f *frame) image(i int, it *onerender.Item) {
	d := f.l.ImageOf(i)
	if d == nil || !(it.Rect.W > 0 && it.Rect.H > 0) {
		return
	}
	if f.r.opt.Images == nil {
		return
	}
	t, ok := f.r.imageTexture(f.ctx, d.Image, d.Version)
	if !ok {
		if ss, isSVG := f.r.opt.Images.(raster.SVGSource); isSVG {
			if _, has := ss.ImageSVG(d.Image); has {
				f.cached(i, it)
			}
		}
		return
	}
	m := f.cur.m
	sx, sy := math.Hypot(m[0], m[1]), math.Hypot(m[2], m[3])
	tw, th := float64(t.w), float64(t.h)
	src := d.Src
	if !(src.W > 0 && src.H > 0) {
		src = onerender.Rect{W: tw, H: th}
	}
	x0 := math.Max(0, math.Min(src.X, tw))
	y0 := math.Max(0, math.Min(src.Y, th))
	x1 := math.Max(x0, math.Min(src.X+src.W, tw))
	y1 := math.Max(y0, math.Min(src.Y+src.H, th))
	if !(x1 > x0 && y1 > y0) {
		return
	}
	smooth := d.Sampling == onerender.SampleSmooth
	dst := it.Rect
	if smooth && ((x1-x0)/(dst.W*sx) >= 2 || (y1-y0)/(dst.H*sy) >= 2) {
		f.cached(i, it)
		return
	}
	if !d.Tiled {
		dst = f.snap(dst)
	}
	var in instance
	kind := kindImage
	if d.Tiled {
		kind = kindTiled
	}
	area := dst
	if d.Tiled {
		area = d.TileArea
	}
	if !f.geometry(&in, area, onerender.Radii{}, kind) {
		return
	}
	in.rect = f4(dst.X, dst.Y, dst.W, dst.H)
	in.color = [4]float32{1, 1, 1, 1}
	in.p2 = f4(x0/tw, y0/th, x1/tw, y1/th)
	if smooth {
		in.p1 = f4((x0+0.5)/tw, (y0+0.5)/th, (x1-0.5)/tw, (y1-0.5)/th)
	} else {
		// Nearest sampling must stay inside the source rectangle too.
		in.p1 = f4((x0+0.5)/tw, (y0+0.5)/th, (x1-0.5)/tw, (y1-0.5)/th)
	}
	if d.Tiled {
		in.p0 = f4(d.TileArea.X, d.TileArea.Y, d.TileArea.W, d.TileArea.H)
		in.p3 = f4(dst.W+d.Gap[0], dst.H+d.Gap[1], dst.W, dst.H)
	} else {
		// A plain image covers the quad up to its (snapped) rectangle.
		in.quad = f4(dst.X-1/math.Max(sx, 1e-9), dst.Y-1/math.Max(sy, 1e-9), dst.X+dst.W+1/math.Max(sx, 1e-9), dst.Y+dst.H+1/math.Max(sy, 1e-9))
	}
	f.add(in, f.cur.clip, texRef{tex: t.tex, nearest: !smooth}, false)
}

// snap moves each edge of a local rectangle to the nearest device pixel edge
// when the transform only scales and moves, as browsers do for images.
func (f *frame) snap(rc onerender.Rect) onerender.Rect {
	m := f.cur.m
	if m[1] != 0 || m[2] != 0 || !(m[0] > 0) || !(m[3] > 0) {
		return rc
	}
	sx, sy, tx, ty := m[0], m[3], m[4], m[5]
	s := func(v, k, t float64) float64 { return (math.Floor(k*v+t+0.5) - t) / k }
	x0, x1 := s(rc.X, sx, tx), s(rc.X+rc.W, sx, tx)
	y0, y1 := s(rc.Y, sy, ty), s(rc.Y+rc.H, sy, ty)
	if !(x1 > x0 && y1 > y0) {
		return rc
	}
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// cached draws an item through the atlas: the CPU rasterizer draws it once at
// the scale it has on screen, with its origin at the same fraction of a device
// pixel, and the texels land one for one on device pixels.
func (f *frame) cached(i int, it *onerender.Item) {
	m := f.cur.m
	sc := m[0]
	if math.Abs(m[1]) > 1e-9 || math.Abs(m[2]) > 1e-9 || !(sc > 1e-9) || math.Abs(m[3]-sc) > 1e-6*sc {
		f.patch(f.devRect(it.Root).Intersect(f.cur.clip))
		return
	}
	if !(it.Local.W > 0 && it.Local.H > 0) {
		return
	}
	a0 := f.r.atlas // cached leaves larger than an eighth of it go to the CPU patch
	dev := mapRect(m, it.Local)
	x0, y0 := int(math.Floor(dev.X))-1, int(math.Floor(dev.Y))-1
	x1, y1 := int(math.Ceil(dev.X+dev.W))+1, int(math.Ceil(dev.Y+dev.H))+1
	w, h := x1-x0, y1-y0
	if w < 1 || h < 1 || w*h > a0.size*a0.size/8 || w > a0.size/2 || h > a0.size/2 {
		f.patch(f.devRect(it.Root).Intersect(f.cur.clip))
		return
	}
	if image.Rect(x0, y0, x1, y1).Intersect(f.cur.clip).Empty() {
		return
	}
	qx, qy := int32(math.Round((m[4]-float64(x0))*64)), int32(math.Round((m[5]-float64(y0))*64))
	key := leafKey{kind: it.Kind, content: it.Content, scale: math.Float64bits(sc), ox: qx, oy: qy}
	a := f.r.atlas
	rc, ok := a.entries[key]
	if !ok {
		var err error
		rc, ok, err = f.rasterLeaf(i, it, key, w, h, sc, float64(qx)/64, float64(qy)/64)
		if err != nil {
			f.patch(f.devRect(it.Root).Intersect(f.cur.clip))
			return
		}
		if !ok {
			return // the atlas is full: Draw flushes it and walks again
		}
	}
	var in instance
	in.quad = f4(float64(x0), float64(y0), float64(x1), float64(y1))
	in.rect = f4(float64(x0), float64(y0), float64(w), float64(h))
	in.m0 = f4(1, 0, 0, 1)
	in.m1 = f4(0, 0, 1, kindImage)
	in.color = [4]float32{1, 1, 1, 1}
	A := float64(a.size)
	in.p2 = f4(float64(rc.x)/A, float64(rc.y)/A, float64(rc.x+rc.w)/A, float64(rc.y+rc.h)/A)
	in.p1 = f4((float64(rc.x)+0.5)/A, (float64(rc.y)+0.5)/A, (float64(rc.x+rc.w)-0.5)/A, (float64(rc.y+rc.h)-0.5)/A)
	f.add(in, f.cur.clip, texRef{nearest: true}, false)
}

// rasterLeaf draws one item into the atlas. ok is false when the atlas is
// full (and f.restart is set unless it was already empty, when the item is
// patched instead).
func (f *frame) rasterLeaf(i int, it *onerender.Item, key leafKey, w, h int, scale, ox, oy float64) (atlasRect, bool, error) {
	a := f.r.atlas
	rc, ok := a.alloc(w, h)
	if !ok {
		if a.used > 0 {
			f.restart = true
			return atlasRect{}, false, nil
		}
		return atlasRect{}, false, errTooBig
	}
	ml, err := miniList(f.l, i, it, onerender.Matrix{1, 0, 0, 1, ox / scale, oy / scale})
	if err != nil {
		return atlasRect{}, false, err
	}
	img, err := raster.RenderContext(f.ctx, ml, w, h, raster.Options{DevicePixelRatio: scale, Background: color.Transparent, Images: f.r.opt.Images})
	if err != nil {
		return atlasRect{}, false, err
	}
	if err := f.r.writeRegion(f.ctx, a.tex, rc.x, rc.y, img); err != nil {
		return atlasRect{}, false, err
	}
	a.entries[key] = rc
	f.r.stats.Leaves++
	return rc, true, nil
}
