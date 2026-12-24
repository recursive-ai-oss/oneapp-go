package gpu2d

import (
	"context"
	"image"
	"math"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
)

// state is what the scopes above an item set: the matrix from the item's
// space to device pixels and the clip in device pixels.
type state struct {
	m    onerender.Matrix
	clip image.Rectangle
	rr   *rrClip // the rounded clip in force, or nil
	// layer is set on a saved state when the scope that saved it opened a
	// layer: popping the scope composites the layer.
	layer *layerInfo
}

// segment is one render pass: the batches drawn into one target.
type segment struct {
	target  *onegpu.Texture // nil: the frame texture
	origin  image.Point     // device pixel of the target's top-left corner
	w, h    int             // size of a layer target (0 for the frame)
	clear   bool
	batches []batch
}

// layerInfo is an open group that draws into its own texture.
type layerInfo struct {
	tex     *layerTex
	bounds  image.Rectangle
	opacity float64
	parent  int // index of the segment that was current when it opened
}

// rrClip is a rounded rectangle in device pixels that every instance is
// multiplied by.
type rrClip struct {
	r      [4]float32
	rx, ry [4]float32
}

// frame is the work of one Draw: the instances, their batches and the regions
// left to the CPU rasterizer.
type frame struct {
	r      *Renderer
	ctx    context.Context
	l      *onerender.DisplayList
	region image.Rectangle
	dpr    float64

	insts   []instance
	segs    []segment
	patches []image.Rectangle
	layers  int // layer textures taken from the pool this walk

	st      []state
	cur     state
	restart bool // the atlas or the gradient table filled up: flush and walk again
}

// devRect converts a rectangle in root CSS px to the device pixels that
// touch it.
func (f *frame) devRect(r onerender.Rect) image.Rectangle {
	if !(r.W > 0 && r.H > 0) {
		return image.Rectangle{}
	}
	return image.Rect(
		clampInt(math.Floor(r.X*f.dpr)), clampInt(math.Floor(r.Y*f.dpr)),
		clampInt(math.Ceil((r.X+r.W)*f.dpr)), clampInt(math.Ceil((r.Y+r.H)*f.dpr)))
}

func clampInt(v float64) int {
	const lim = 1 << 28
	if v > lim {
		return lim
	}
	if v < -lim {
		return -lim
	}
	return int(v)
}

// axisAligned reports whether m maps rectangles to rectangles without
// flipping them.
func axisAligned(m onerender.Matrix) bool {
	return math.Abs(m[1]) < 1e-9 && math.Abs(m[2]) < 1e-9 && m[0] > 0 && m[3] > 0
}

// mapRect returns the bounding box of a rectangle through m.
func mapRect(m onerender.Matrix, r onerender.Rect) onerender.Rect {
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{r.X, r.Y}, {r.X + r.W, r.Y}, {r.X, r.Y + r.H}, {r.X + r.W, r.Y + r.H}} {
		x, y := m.Apply(p[0], p[1])
		x0, x1 = math.Min(x0, x), math.Max(x1, x)
		y0, y1 = math.Min(y0, y), math.Max(y1, y)
	}
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// texRef names the texture an instance samples; a nil texture is the atlas.
type texRef struct {
	tex     *onegpu.Texture
	nearest bool
}

// add appends an instance to the current batch, or starts one.
func (f *frame) add(in instance, scissor image.Rectangle, ref texRef, opaque bool) {
	scissor = scissor.Intersect(f.region)
	if scissor.Empty() {
		return
	}
	if rr := f.cur.rr; rr != nil {
		in.cr, in.crx, in.cry = rr.r, rr.rx, rr.ry
	}
	f.insts = append(f.insts, in)
	seg := &f.segs[len(f.segs)-1]
	if n := len(seg.batches); n > 0 {
		b := &seg.batches[n-1]
		if b.scissor == scissor && b.tex == ref.tex && b.nearest == ref.nearest && b.opaque == opaque {
			b.count++
			return
		}
	}
	seg.batches = append(seg.batches, batch{scissor: scissor, tex: ref.tex, nearest: ref.nearest, opaque: opaque, first: len(f.insts) - 1, count: 1})
}

// patch records a device rectangle the CPU rasterizer will draw.
func (f *frame) patch(r image.Rectangle) {
	r = r.Intersect(f.region)
	if r.Empty() {
		return
	}
	f.patches = append(f.patches, r)
}

// walk goes through the list once.
func (f *frame) walk() {
	items := f.l.Items()
	f.cur = state{m: onerender.Matrix{f.dpr, 0, 0, f.dpr, 0, 0}, clip: f.region}
	f.st = f.st[:0]
	f.segs = append(f.segs[:0], segment{})
	f.layers = 0
	for i := 0; i < len(items) && !f.restart; i++ {
		it := &items[i]
		switch it.Kind {
		case onerender.ItemFillRect, onerender.ItemFillRoundedRect, onerender.ItemFillPath, onerender.ItemBorder,
			onerender.ItemBoxShadow, onerender.ItemImage, onerender.ItemGlyphRun, onerender.ItemSVG:
			if !f.visible(it) {
				continue
			}
			f.leaf(i, it)
		case onerender.ItemBackdropFilter:
			f.patch(f.devRect(it.Root).Intersect(f.cur.clip))
		case onerender.ItemPushClipRect:
			if axisAligned(f.cur.m) {
				d := mapRect(f.cur.m, it.Rect)
				c := image.Rect(clampInt(math.Round(d.X)), clampInt(math.Round(d.Y)), clampInt(math.Round(d.X+d.W)), clampInt(math.Round(d.Y+d.H)))
				f.st = append(f.st, f.cur)
				f.cur.clip = f.cur.clip.Intersect(c)
				continue
			}
			i = f.patchScope(i)
		case onerender.ItemPushClipRRect:
			if axisAligned(f.cur.m) && f.cur.rr == nil && !it.Radii.IsZero() {
				m := f.cur.m
				d := mapRect(m, it.Rect)
				ra := it.Radii
				rr := &rrClip{r: f4(d.X, d.Y, d.W, d.H)}
				for k := 0; k < 4; k++ {
					rr.rx[k], rr.ry[k] = float32(ra[2*k]*m[0]), float32(ra[2*k+1]*m[3])
				}
				c := image.Rect(clampInt(math.Floor(d.X)), clampInt(math.Floor(d.Y)), clampInt(math.Ceil(d.X+d.W)), clampInt(math.Ceil(d.Y+d.H)))
				f.st = append(f.st, f.cur)
				f.cur.clip = f.cur.clip.Intersect(c)
				f.cur.rr = rr
				continue
			}
			if it.Radii.IsZero() && axisAligned(f.cur.m) {
				d := mapRect(f.cur.m, it.Rect)
				c := image.Rect(clampInt(math.Round(d.X)), clampInt(math.Round(d.Y)), clampInt(math.Round(d.X+d.W)), clampInt(math.Round(d.Y+d.H)))
				f.st = append(f.st, f.cur)
				f.cur.clip = f.cur.clip.Intersect(c)
				continue
			}
			i = f.patchScope(i)
		case onerender.ItemPopClip:
			f.pop()
		case onerender.ItemPushTransform:
			f.st = append(f.st, f.cur)
			f.cur.m = f.cur.m.Mul(it.Matrix)
		case onerender.ItemPopTransform:
			f.pop()
		case onerender.ItemPushGroup:
			if it.Opacity >= 1 && it.Blend == onerender.BlendNormal {
				f.st = append(f.st, f.cur)
				continue
			}
			if it.Blend == onerender.BlendNormal {
				switch f.openLayer(i, it) {
				case layerOpened:
					continue
				case layerEmpty:
					if it.Match > int32(i) {
						i = int(it.Match)
					}
					continue
				}
			}
			i = f.patchScope(i)
		case onerender.ItemPopGroup:
			f.pop()
		case onerender.ItemBeginTag, onerender.ItemEndTag, onerender.ItemPushHost, onerender.ItemPopHost:
			// Structure only.
		default:
			// Clips to rounded rectangles and paths, filters, masks, 3D.
			if it.Kind.IsPush() {
				i = f.patchScope(i)
			}
		}
	}
}

func (f *frame) pop() {
	n := len(f.st)
	if n == 0 {
		return
	}
	s := f.st[n-1]
	f.st = f.st[:n-1]
	f.cur = s
	f.cur.layer = nil
	if s.layer != nil {
		f.finishLayer(s.layer)
	}
}

// visible reports whether a painting item can touch the region.
func (f *frame) visible(it *onerender.Item) bool {
	d := f.devRect(it.Root)
	return !d.Intersect(f.cur.clip).Empty()
}

// scopeBounds returns the device rectangle the content of the scope that
// starts at item i can touch, widened by one pixel for anti-aliasing.
func (f *frame) scopeBounds(i int) image.Rectangle {
	items := f.l.Items()
	it := &items[i]
	end := int(it.Match)
	if end < i {
		end = len(items) - 1
	}
	if it.Kind == onerender.ItemPushTransform3D {
		return f.cur.clip
	}
	var u image.Rectangle
	for j := i + 1; j < end; j++ {
		c := &items[j]
		if c.Kind > onerender.ItemSVG && c.Kind != onerender.ItemBackdropFilter {
			continue
		}
		b := c.Layer
		if !(b.W > 0 && b.H > 0) {
			b = c.Root
		}
		u = u.Union(f.devRect(b))
	}
	return u.Inset(-1)
}

// patchScope hands the scope that starts at item i to the CPU rasterizer and
// returns the index of its pop.
func (f *frame) patchScope(i int) int {
	items := f.l.Items()
	end := int(items[i].Match)
	if end < i {
		end = len(items) - 1
	}
	f.patch(f.scopeBounds(i).Intersect(f.cur.clip))
	return end
}
