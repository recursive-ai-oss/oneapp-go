package gpu2d

import (
	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
)

// layerTex is a render target that holds the content of a group until it is
// composited. Textures are kept between frames and handed out by size.
type layerTex struct {
	tex  *onegpu.Texture
	w, h int
}

// layer returns the n-th layer texture of the frame, at least w by h.
func (r *Renderer) layer(n, w, h int) (*layerTex, bool) {
	for len(r.layerPool) <= n {
		r.layerPool = append(r.layerPool, nil)
	}
	if t := r.layerPool[n]; t != nil && t.w >= w && t.h >= h {
		return t, true
	}
	nw, nh := (w+63)&^63, (h+63)&^63
	if max := int(r.dev.Capabilities().MaxTextureSize); max > 0 && (nw > max || nh > max) {
		return nil, false
	}
	tex, err := r.dev.NewTexture(onegpu.Texture2D(uint32(nw), uint32(nh), onegpu.FormatRgba8Unorm, onegpu.TextureRenderTarget|onegpu.TextureSampled))
	if err != nil {
		return nil, false
	}
	if old := r.layerPool[n]; old != nil {
		r.dropGroups(old.tex)
		old.tex.Close()
	}
	t := &layerTex{tex: tex, w: nw, h: nh}
	r.layerPool[n] = t
	return t, true
}

const (
	layerOpened  = iota // the group draws into a layer until its pop
	layerEmpty          // nothing of the group shows: skip to its pop
	layerRefused        // no layer can be made: the CPU rasterizer draws the group
)

// openLayer starts drawing the group at item i into a layer.
func (f *frame) openLayer(i int, it *onerender.Item) int {
	bounds := f.scopeBounds(i).Intersect(f.cur.clip)
	if bounds.Empty() {
		return layerEmpty
	}
	lt, ok := f.r.layer(f.layers, bounds.Dx(), bounds.Dy())
	if !ok {
		return layerRefused
	}
	f.layers++
	li := &layerInfo{tex: lt, bounds: bounds, opacity: it.Opacity, parent: len(f.segs) - 1}
	saved := f.cur
	saved.layer = li
	f.st = append(f.st, saved)
	// Inside, the outer rounded clip is not applied (it shapes the composite),
	// and nothing is drawn outside the layer.
	f.cur.rr = nil
	f.cur.clip = bounds
	f.segs = append(f.segs, segment{target: lt.tex, origin: bounds.Min, w: lt.w, h: lt.h, clear: true})
	return layerOpened
}

// finishLayer composites a layer into the segment it was opened in: the
// parent continues in a new pass, since the layer's pass runs between.
func (f *frame) finishLayer(li *layerInfo) {
	parent := f.segs[li.parent]
	f.segs = append(f.segs, segment{target: parent.target, origin: parent.origin, w: parent.w, h: parent.h})
	b := li.bounds
	lt := li.tex
	var in instance
	in.quad = f4(float64(b.Min.X), float64(b.Min.Y), float64(b.Max.X), float64(b.Max.Y))
	in.rect = f4(float64(b.Min.X), float64(b.Min.Y), float64(b.Dx()), float64(b.Dy()))
	in.m0 = f4(1, 0, 0, 1)
	in.m1 = f4(0, 0, 1, kindImage)
	in.color = [4]float32{1, 1, 1, float32(li.opacity)}
	tw, th := float64(lt.w), float64(lt.h)
	in.p2 = f4(0, 0, float64(b.Dx())/tw, float64(b.Dy())/th)
	in.p1 = f4(0.5/tw, 0.5/th, (float64(b.Dx())-0.5)/tw, (float64(b.Dy())-0.5)/th)
	f.add(in, f.cur.clip, texRef{tex: lt.tex, nearest: true}, false)
}
