package canvas

import (
	"image"
	"math"
	"slices"

	"recursiveai.org/go/oneimage"
)

// shape draws the coverage of one thing into a bitmap of the given origin with
// a brush that works in bitmap coordinates.
type shape struct {
	bounds image.Rectangle // where it can paint, in bitmap pixels
	draw   func(dst *oneimage.Pixmap, b oneimage.Brush, shift oneimage.Matrix3x2) error
}

// brush paints a Paint, which lives in user space, onto device pixels.
type brush struct {
	p      Paint
	inv    Matrix
	alpha  float32
	ox, oy int // the bitmap pixel at the target's (0, 0)
}

// FillRow implements oneimage.Brush.
func (b *brush) FillRow(x, y int, rgba []float32) {
	for i := 0; i < len(rgba)/4; i++ {
		u, v := b.inv.Apply(float64(x+b.ox+i)+0.5, float64(y+b.oy)+0.5)
		c := b.p.shade(u, v)
		c[3] *= b.alpha
		copy(rgba[i*4:], c[:])
	}
}

// brushFor returns the brush of a paint under the transform in force.
func (c *Context) brushFor(p Paint, ox, oy int) (oneimage.Brush, bool) {
	if s, ok := p.(solid); ok {
		s.A = uint8(math.Round(float64(s.A) * c.alpha))
		return oneimage.SolidBrush(colorNRGBA(s)), true
	}
	inv, ok := c.m.Invert()
	if !ok {
		return nil, false
	}
	if pat, ok := p.(*Pattern); ok {
		q := *pat
		q.smooth = c.smooth
		p = &q
	}
	return &brush{p: p, inv: inv, alpha: float32(c.alpha), ox: ox, oy: oy}, true
}

func deviceBounds(x0, y0, x1, y1 float64) image.Rectangle {
	lim := func(v float64) int { return int(max(-1e7, min(v, 1e7))) }
	if !(x0 <= x1 && y0 <= y1) {
		return image.Rectangle{}
	}
	return image.Rect(lim(math.Floor(x0)), lim(math.Floor(y0)), lim(math.Ceil(x1)), lim(math.Ceil(y1)))
}

func (c *Context) fillDevice(p *Path, rule FillRule, paint Paint) {
	if c.dev != nil {
		if !p.Empty() {
			c.dev.fill(&c.state, p, rule, paint)
			c.dirty()
		}
		return
	}
	path, ok := p.image(Identity())
	if !ok {
		return
	}
	c.paint(paint, shape{
		bounds: deviceBounds(p.bounds()),
		draw: func(dst *oneimage.Pixmap, b oneimage.Brush, shift oneimage.Matrix3x2) error {
			return dst.FillPath(b, path, oneimage.WithFillRule(rule.image()), oneimage.WithTransform(shift))
		},
	})
}

func (c *Context) pen(b oneimage.Brush) (oneimage.Pen, bool) {
	pen := oneimage.NewPen(b, c.lineWidth).
		WithCap([...]oneimage.StrokeCap{oneimage.CapButt, oneimage.CapRound, oneimage.CapSquare}[c.cap]).
		WithJoin([...]oneimage.StrokeJoin{oneimage.JoinMiter, oneimage.JoinRound, oneimage.JoinBevel}[c.join]).
		WithMiterLimit(max(1, c.miter))
	var total float64
	for _, v := range c.dash {
		total += v
	}
	// A pattern much finer than a pixel is indistinguishable from a solid line
	// and would cost a dash for every step of it.
	if total*c.scale() >= 0.25 {
		pen = pen.WithDash(c.dash, c.dashOffset)
	}
	return pen, c.lineWidth*c.scale() < 1e6
}

// scale is the largest stretch of the transform.
func (c *Context) scale() float64 {
	return math.Hypot(c.m[0], c.m[1]) + math.Hypot(c.m[2], c.m[3])
}

// strokeUser strokes p, whose points to maps into user space, so that the pen
// follows the transform.
func (c *Context) strokeUser(p *Path, to Matrix, paint Paint) {
	if c.dev != nil {
		if !p.Empty() {
			c.dev.stroke(&c.state, p, to, paint)
			c.dirty()
		}
		return
	}
	path, ok := p.image(to)
	if !ok {
		return
	}
	x0, y0, x1, y1 := p.bounds()
	if to == Identity() {
		x0, y0, x1, y1 = boxThrough(c.m, x0, y0, x1, y1)
	}
	grow := c.lineWidth * c.scale() * max(1, c.miter, math.Sqrt2)
	m := c.m
	c.paint(paint, shape{
		bounds: deviceBounds(x0-grow, y0-grow, x1+grow, y1+grow),
		draw: func(dst *oneimage.Pixmap, b oneimage.Brush, shift oneimage.Matrix3x2) error {
			pen, ok := c.pen(b)
			if !ok {
				return nil
			}
			return dst.StrokePath(pen, path, oneimage.WithTransform(oneimage.Matrix3x2(Matrix(shift).Multiply(m))))
		},
	})
}

func boxThrough(m Matrix, x0, y0, x1, y1 float64) (float64, float64, float64, float64) {
	ax, ay := math.Inf(1), math.Inf(1)
	bx, by := math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		x, y := m.Apply(p[0], p[1])
		ax, ay, bx, by = min(ax, x), min(ay, y), max(bx, x), max(by, y)
	}
	return ax, ay, bx, by
}

// unbounded reports whether an operation changes pixels the shape does not
// cover.
func (op CompositeOp) unbounded() bool {
	return op == Copy || op == SourceIn || op == SourceOut || op == DestinationIn || op == DestinationAtop
}

func (op CompositeOp) modes() (oneimage.BlendMode, oneimage.AlphaComposition) {
	porter := [...]oneimage.AlphaComposition{
		SourceOver: oneimage.CompSrcOver, SourceIn: oneimage.CompSrcIn, SourceOut: oneimage.CompSrcOut,
		SourceAtop: oneimage.CompSrcAtop, DestinationOver: oneimage.CompDestOver, DestinationIn: oneimage.CompDestIn,
		DestinationOut: oneimage.CompDestOut, DestinationAtop: oneimage.CompDestAtop, Lighter: oneimage.CompPlus,
		Copy: oneimage.CompSrc, Xor: oneimage.CompXor,
	}
	if op <= Xor {
		return oneimage.BlendNormal, porter[op]
	}
	blend := [...]oneimage.BlendMode{
		oneimage.BlendMultiply, oneimage.BlendScreen, oneimage.BlendOverlay, oneimage.BlendDarken, oneimage.BlendLighten,
		oneimage.BlendColorDodge, oneimage.BlendColorBurn, oneimage.BlendHardLight, oneimage.BlendSoftLight,
		oneimage.BlendDifference, oneimage.BlendExclusion, oneimage.BlendHue, oneimage.BlendSaturation,
		oneimage.BlendColor, oneimage.BlendLuminosity,
	}
	return blend[op-Multiply], oneimage.CompSrcOver
}

func (c *Context) shadows() bool {
	return c.shadow.A > 0 && (c.shadowBlur > 0 || c.shadowX != 0 || c.shadowY != 0)
}

// paint puts a shape on the bitmap with the filter, shadow, clip and operation
// in force (HTML Standard section 4.12.5.1, the drawing model).
func (c *Context) paint(p Paint, s shape) {
	if c.img.Rect.Empty() {
		return
	}
	defer c.dirty()
	if c.op == SourceOver && len(c.filters) == 0 && !c.shadows() && c.clip == nil {
		if b, ok := c.brushFor(p, 0, 0); ok {
			// The error can only say the geometry is beyond the rasterizer's
			// bounds, and then nothing is drawn, which is what a canvas does.
			_ = s.draw(c.pm, b, oneimage.IdentityMatrix)
		}
		return
	}
	// Draw the shape alone, on a layer that reaches as far as its filter and
	// shadow can see.
	sigma := min(c.shadowBlur, maxBlur) / 2
	pad := filterReach(c.filters)
	reach := pad + int(math.Ceil(3*sigma))
	region := s.bounds.Inset(-reach - 1)
	dx, dy := int(max(-1e7, min(math.Round(c.shadowX), 1e7))), int(max(-1e7, min(math.Round(c.shadowY), 1e7)))
	// What the layer must hold: the pixels of the bitmap, and those a shadow or
	// filter brings in from outside it.
	view := c.img.Rect.Inset(-reach - 1)
	if c.shadows() {
		view = view.Union(view.Sub(image.Pt(dx, dy)))
	}
	region = region.Intersect(view)
	var layer *image.NRGBA
	if !region.Empty() && sizeOK(region.Dx(), region.Dy()) {
		layer = image.NewNRGBA(image.Rect(0, 0, region.Dx(), region.Dy()))
		if b, ok := c.brushFor(p, region.Min.X, region.Min.Y); ok {
			shift := oneimage.TranslationMatrix(float64(-region.Min.X), float64(-region.Min.Y))
			_ = s.draw(pixmap(layer), b, shift)
		}
		if len(c.filters) > 0 {
			layer = applyFilters(layer, c.filters)
		}
		layer.Rect = layer.Rect.Add(region.Min)
	}
	c.composite(layer, dx, dy, sigma)
}

// composite adds the shadow of a layer and then the layer itself.
func (c *Context) composite(layer *image.NRGBA, dx, dy int, sigma float64) {
	if c.shadows() && layer != nil {
		c.blend(shadowOf(layer, c, dx, dy, sigma))
	}
	c.blend(layer)
}

// blend combines a layer, placed by its Rect, with the bitmap.
func (c *Context) blend(layer *image.NRGBA) {
	area := c.img.Rect
	var lr image.Rectangle
	if layer != nil {
		lr = layer.Rect.Intersect(area)
	}
	if !c.op.unbounded() {
		area = lr
	}
	if area.Empty() {
		return
	}
	mode, comp := c.op.modes()
	w := area.Dx()
	dst, src, out := make([]float32, w*4), make([]float32, w*4), make([]float32, w*4)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := c.img.Pix[c.img.PixOffset(area.Min.X, y):][: w*4 : w*4]
		for i, v := range row {
			dst[i] = float32(v) / 255
		}
		clear(src)
		if y >= lr.Min.Y && y < lr.Max.Y {
			in := layer.Pix[layer.PixOffset(lr.Min.X, y):][:lr.Dx()*4]
			for i, v := range in {
				src[(lr.Min.X-area.Min.X)*4+i] = float32(v) / 255
			}
		}
		copy(out, dst)
		oneimage.BlendRow(out, src, mode, comp, 1)
		if c.clip != nil {
			cov := c.clip.Pix[c.clip.PixOffset(area.Min.X, y):][:w]
			for i, k := range cov {
				if k != 255 {
					mix(out[i*4:i*4+4], dst[i*4:i*4+4], float32(k)/255)
				}
			}
		}
		for i := range w {
			o := out[i*4 : i*4+4 : i*4+4]
			if c.opaque {
				o[3] = 1
			}
			for k, v := range o {
				row[i*4+k] = uint8(max(0, min(v, 1))*255 + 0.5)
			}
		}
	}
}

// mix sets out to the straight-alpha pixel a fraction k of the way from d to
// out, interpolating premultiplied.
func mix(out, d []float32, k float32) {
	a := d[3] + (out[3]-d[3])*k
	for i := range 3 {
		p := d[i]*d[3] + (out[i]*out[3]-d[i]*d[3])*k
		if a > 0 {
			out[i] = p / a
		} else {
			out[i] = 0
		}
	}
	out[3] = a
}

// shadowOf is the layer's coverage in the shadow colour, blurred and moved.
func shadowOf(layer *image.NRGBA, c *Context, dx, dy int, sigma float64) *image.NRGBA {
	w, h := layer.Rect.Dx(), layer.Rect.Dy()
	a := make([]float32, w*h)
	for y := range h {
		row := layer.Pix[y*layer.Stride:]
		for x := range w {
			a[y*w+x] = float32(row[x*4+3]) / 255
		}
	}
	blur(a, w, h, 1, sigma)
	out := image.NewNRGBA(layer.Rect.Add(image.Pt(dx, dy)))
	col := c.shadow
	for i, v := range a {
		al := uint8(max(0, min(v, 1))*float32(col.A) + 0.5)
		if al != 0 {
			copy(out.Pix[i*4:], []uint8{col.R, col.G, col.B, al})
		}
	}
	return out
}

// blur approximates a Gaussian of deviation sigma with three box blurs
// (Filter Effects 1, feGaussianBlur) over an image of n channels.
func blur(p []float32, w, h, n int, sigma float64) {
	if !(sigma > 0) || w == 0 || h == 0 {
		return
	}
	size := int(math.Floor(sigma*3*math.Sqrt(2*math.Pi)/4 + 0.5))
	if size < 2 {
		size = 2
	}
	r := size / 2
	line := make([]float32, max(w, h)*n)
	pass := func(count, length, step, stride int) {
		for i := range count {
			base := i * stride
			for j := range length {
				copy(line[j*n:j*n+n], p[base+j*step:])
			}
			for k := range n {
				var sum float32
				for j := -r; j <= r; j++ {
					if j >= 0 && j < length {
						sum += line[j*n+k]
					}
				}
				for j := range length {
					p[base+j*step+k] = sum / float32(2*r+1)
					if j+r+1 < length {
						sum += line[(j+r+1)*n+k]
					}
					if j-r >= 0 {
						sum -= line[(j-r)*n+k]
					}
				}
			}
		}
	}
	for range 3 {
		pass(h, w, n, w*n)
		pass(w, h, w*n, n)
	}
}

// erase clears the coverage of a path.
func (c *Context) erase(p *Path) {
	if c.dev != nil {
		if !p.Empty() {
			c.dev.erase(&c.state, p)
			c.dirty()
		}
		return
	}
	path, ok := p.image(Identity())
	b := deviceBounds(p.bounds()).Intersect(c.img.Rect)
	if !ok || b.Empty() {
		return
	}
	cov := c.coverage(path, b, NonZero)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			k := int(cov.AlphaAt(x, y).A)
			if c.clip != nil {
				k = k * int(c.clip.AlphaAt(x, y).A) / 255
			}
			if k == 0 {
				continue
			}
			px := c.img.Pix[c.img.PixOffset(x, y):][:4]
			if c.opaque {
				for i := range 3 {
					px[i] = uint8((int(px[i])*(255-k) + 127) / 255)
				}
				continue
			}
			px[3] = uint8((int(px[3])*(255-k) + 127) / 255)
			if px[3] == 0 {
				clear(px)
			}
		}
	}
	c.dirty()
}

// coverage is how much of each pixel of r the path covers.
func (c *Context) coverage(path oneimage.Path, r image.Rectangle, rule FillRule) *image.Alpha {
	tmp := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	_ = pixmap(tmp).FillPath(oneimage.SolidBrush(white), path, oneimage.WithFillRule(rule.image()),
		oneimage.WithTransform(oneimage.TranslationMatrix(float64(-r.Min.X), float64(-r.Min.Y))))
	out := image.NewAlpha(r)
	for i := range out.Pix {
		out.Pix[i] = tmp.Pix[i*4+3]
	}
	return out
}

func (c *Context) clipDevice(p *Path, rule FillRule) {
	if c.dev != nil {
		if len(c.clips) < maxSaved {
			step := clipStep{Path{segs: slices.Clone(p.segs)}, rule}
			c.clips = append(slices.Clip(c.clips), step)
		}
		return
	}
	var cov *image.Alpha
	if path, ok := p.image(Identity()); ok {
		cov = c.coverage(path, c.img.Rect, rule)
	} else {
		cov = image.NewAlpha(c.img.Rect) // an empty path clips everything
	}
	if c.clip != nil {
		for i, v := range c.clip.Pix {
			cov.Pix[i] = uint8((int(cov.Pix[i])*int(v) + 127) / 255)
		}
	}
	c.clip = cov
}
