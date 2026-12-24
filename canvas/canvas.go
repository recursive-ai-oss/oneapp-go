package canvas

import (
	"image"
	"image/color"
	"math"
	"recursiveai.org/go/oneapp/internal/canvashook"
	"slices"

	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/onerender"
)

// FillRule says which parts of a path that crosses itself are inside.
type FillRule uint8

// The fill rules.
const (
	NonZero FillRule = iota
	EvenOdd
)

func (r FillRule) image() oneimage.FillRule {
	if r == EvenOdd {
		return oneimage.FillEvenOdd
	}
	return oneimage.FillNonZero
}

// LineCap is how the ends of a stroked line look.
type LineCap uint8

// The line caps.
const (
	CapButt LineCap = iota
	CapRound
	CapSquare
)

// LineJoin is how two stroked segments meet.
type LineJoin uint8

// The line joins.
const (
	JoinMiter LineJoin = iota
	JoinRound
	JoinBevel
)

// CompositeOp is a globalCompositeOperation: how what is drawn combines with
// the bitmap (Compositing and Blending Level 1).
type CompositeOp uint8

// The operations, in the order the specification names them.
const (
	SourceOver CompositeOp = iota
	SourceIn
	SourceOut
	SourceAtop
	DestinationOver
	DestinationIn
	DestinationOut
	DestinationAtop
	Lighter
	Copy
	Xor
	Multiply
	Screen
	Overlay
	Darken
	Lighten
	ColorDodge
	ColorBurn
	HardLight
	SoftLight
	Difference
	Exclusion
	Hue
	Saturation
	Color
	Luminosity
	numOps
)

// state is what Save keeps.
type state struct {
	m            Matrix
	fill, stroke Paint
	alpha        float64
	op           CompositeOp
	filter       string
	filters      []filterFunc
	smooth       bool
	quality      SmoothingQuality

	lineWidth  float64
	cap        LineCap
	join       LineJoin
	miter      float64
	dash       []float64
	dashOffset float64

	shadow           color.NRGBA
	shadowBlur       float64
	shadowX, shadowY float64

	text  TextStyle
	clip  *image.Alpha // coverage, nil for none; never changed in place
	clips []clipStep   // for a device, in place of clip
}

func initialState() state {
	black := Solid(color.Black)
	return state{
		m: Identity(), fill: black, stroke: black, alpha: 1, filter: "none", smooth: true,
		lineWidth: 1, miter: 10, text: defaultText(),
	}
}

// Context draws on a bitmap with the operations of the HTML Standard's 2D
// rendering context (section 4.12.5). Coordinates are bitmap pixels, y down,
// under the current transform. As the standard says, a call with an argument
// that is not finite, or a setting out of range, is ignored.
//
// A Context is not safe for use by several goroutines at once. One that
// belongs to a page must be used on the goroutine that runs the page.
type Context struct {
	img    *image.NRGBA
	pm     *oneimage.Pixmap
	opaque bool
	extra  Settings // what New was given besides opaque
	state
	stack []state
	path  Path // the current path, in bitmap pixels

	fonts   *onerender.Fonts
	shaped  map[shapeKey]*shapedText
	line    *linePage
	changed func()
	sync    func()
	resized func(int, int)
	dev     device     // nil when the context rasterizes itself
	set     typesetter // text for a context that rasterizes itself
}

// Option configures New.
type Option func(*Context)

// Opaque makes a bitmap without transparency, as getContext("2d", {alpha:
// false}) does: it starts black and everything is composited over that.
func Opaque() Option { return func(c *Context) { c.opaque = true } }

// The bounds on a bitmap: each side and the number of pixels.
const (
	maxSide   = 32767
	maxPixels = 1 << 26
)

func sizeOK(w, h int) bool {
	return w >= 0 && h >= 0 && w <= maxSide && h <= maxSide && w*h <= maxPixels
}

// New returns a context on a transparent bitmap of width by height pixels. A
// size that is negative or too large (a side over 32767, or over 64 million
// pixels) gives an empty bitmap, on which drawing does nothing.
func New(width, height int, opts ...Option) *Context {
	c := &Context{set: engineText{}}
	for _, o := range opts {
		o(c)
	}
	c.alloc(width, height)
	c.state = initialState()
	return c
}

func (c *Context) alloc(w, h int) {
	if !sizeOK(w, h) {
		w, h = 0, 0
	}
	if c.dev != nil {
		// The pixels are the device's; only the size is kept here.
		c.img = &image.NRGBA{Rect: image.Rect(0, 0, w, h), Stride: 4 * w}
		return
	}
	if c.img == nil || c.img.Rect.Dx() != w || c.img.Rect.Dy() != h {
		c.img = image.NewNRGBA(image.Rect(0, 0, w, h))
		c.pm = pixmap(c.img)
	}
	c.clearAll()
}

func pixmap(img *image.NRGBA) *oneimage.Pixmap {
	return &oneimage.Pixmap{Rect: img.Rect, Format: oneimage.NRGBA8, Stride: img.Stride, Pix8: img.Pix}
}

func (c *Context) clearAll() {
	clear(c.img.Pix)
	if c.opaque {
		for i := 3; i < len(c.img.Pix); i += 4 {
			c.img.Pix[i] = 255
		}
	}
}

// Image returns the bitmap itself, with straight alpha; in a browser, a copy of
// it. Read it on the goroutine that draws; Resize replaces it.
func (c *Context) Image() *image.NRGBA {
	c.before()
	if c.dev != nil {
		// A copy of what the device shows now.
		img := image.NewNRGBA(c.img.Rect)
		if !img.Rect.Empty() {
			c.dev.pixels(img)
		}
		return img
	}
	return c.img
}

// Width is the bitmap's width in pixels.
func (c *Context) Width() int {
	c.before()
	return c.img.Rect.Dx()
}

// Height is the bitmap's height in pixels.
func (c *Context) Height() int {
	c.before()
	return c.img.Rect.Dy()
}

// Resize gives the bitmap a new size, as setting a canvas's width or height
// does: the bitmap becomes transparent, and the drawing state, the path and the
// saved states are reset, even when the size is the one it had.
func (c *Context) Resize(width, height int) {
	if c.dev != nil {
		if !sizeOK(width, height) {
			width, height = 0, 0
		}
		c.dev.resize(width, height)
	}
	c.alloc(width, height)
	c.reset()
	c.dirty()
	if c.resized != nil {
		c.resized(c.img.Rect.Dx(), c.img.Rect.Dy())
	}
}

// Reset clears the bitmap and returns the context to its initial state.
func (c *Context) Reset() {
	c.before()
	if c.dev != nil {
		c.dev.resize(c.img.Rect.Dx(), c.img.Rect.Dy())
	} else {
		c.clearAll()
	}
	c.reset()
	c.dirty()
}

func (c *Context) reset() {
	c.state = initialState()
	c.stack = c.stack[:0]
	c.path.Reset()
}

func (c *Context) before() {
	if c.sync != nil {
		c.sync()
	}
}

func (c *Context) dirty() {
	if c.changed != nil {
		c.changed()
	}
}

// maxSaved bounds the state stack.
const maxSaved = 4096

// Save keeps the drawing state, to be brought back by Restore.
func (c *Context) Save() {
	c.before()
	if len(c.stack) < maxSaved {
		s := c.state
		c.stack = append(c.stack, s)
	}
}

// Restore brings back the state of the last Save; with none it does nothing.
func (c *Context) Restore() {
	c.before()
	if n := len(c.stack); n > 0 {
		c.state = c.stack[n-1]
		c.stack = c.stack[:n-1]
	}
}

// CurrentTransform returns the transform in force.
func (c *Context) CurrentTransform() Matrix { return c.m }

// SetTransform replaces the transform.
func (c *Context) SetTransform(m Matrix) {
	c.before()
	if finite(m[0], m[1], m[2], m[3], m[4], m[5]) {
		c.m = m
	}
}

// Transform multiplies the transform by m.
func (c *Context) Transform(m Matrix) {
	c.before()
	if finite(m[0], m[1], m[2], m[3], m[4], m[5]) {
		c.m = c.m.Multiply(m)
	}
}

// ResetTransform returns to the identity.
func (c *Context) ResetTransform() { c.SetTransform(Identity()) }

// Translate moves the origin.
func (c *Context) Translate(x, y float64) { c.Transform(Matrix{1, 0, 0, 1, x, y}) }

// Scale scales user space.
func (c *Context) Scale(x, y float64) { c.Transform(Matrix{x, 0, 0, y, 0, 0}) }

// Rotate turns user space clockwise by angle radians.
func (c *Context) Rotate(angle float64) {
	s, co := math.Sincos(angle)
	c.Transform(Matrix{co, s, -s, co, 0, 0})
}

// SetFillStyle sets what Fill, FillRect and FillText paint with.
func (c *Context) SetFillStyle(p Paint) {
	c.before()
	if p != nil && p != Paint((*Gradient)(nil)) && p != Paint((*Pattern)(nil)) {
		c.fill = p
	}
}

// SetStrokeStyle sets what Stroke, StrokeRect and StrokeText paint with.
func (c *Context) SetStrokeStyle(p Paint) {
	c.before()
	if p != nil && p != Paint((*Gradient)(nil)) && p != Paint((*Pattern)(nil)) {
		c.stroke = p
	}
}

// SetFillColor fills with one colour.
func (c *Context) SetFillColor(col color.Color) { c.SetFillStyle(Solid(col)) }

// SetStrokeColor strokes with one colour.
func (c *Context) SetStrokeColor(col color.Color) { c.SetStrokeStyle(Solid(col)) }

// GlobalAlpha is the opacity everything is drawn with, 1 at first.
func (c *Context) GlobalAlpha() float64 { return c.alpha }

// SetGlobalAlpha sets the opacity, from 0 to 1.
func (c *Context) SetGlobalAlpha(a float64) {
	c.before()
	if a >= 0 && a <= 1 {
		c.alpha = a
	}
}

// SetCompositeOperation sets how drawing combines with the bitmap.
func (c *Context) SetCompositeOperation(op CompositeOp) {
	c.before()
	if op < numOps {
		c.op = op
	}
}

// SetImageSmoothing chooses whether scaled pictures and patterns are smoothed,
// which they are at first.
func (c *Context) SetImageSmoothing(on bool) {
	c.before()
	c.smooth = on
}

// SetLineWidth sets the width of strokes, 1 at first.
func (c *Context) SetLineWidth(w float64) {
	c.before()
	if w > 0 && finite(w) {
		c.lineWidth = w
	}
}

// SetLineCap sets how lines end.
func (c *Context) SetLineCap(v LineCap) {
	c.before()
	if v <= CapSquare {
		c.cap = v
	}
}

// SetLineJoin sets how segments meet.
func (c *Context) SetLineJoin(v LineJoin) {
	c.before()
	if v <= JoinBevel {
		c.join = v
	}
}

// SetMiterLimit sets how far a mitered corner may reach, in half line widths:
// 10 at first.
func (c *Context) SetMiterLimit(v float64) {
	c.before()
	if v > 0 && finite(v) {
		c.miter = v
	}
}

// maxDashes bounds a dash pattern.
const maxDashes = 1024

// SetLineDash sets the lengths of dashes and gaps in turn; none draws a solid
// line. A list of odd length is used twice.
func (c *Context) SetLineDash(d ...float64) {
	c.before()
	if len(d) > maxDashes {
		return
	}
	for _, v := range d {
		if !(v >= 0) || !finite(v) {
			return
		}
	}
	d = slices.Clone(d)
	if len(d)%2 == 1 {
		d = append(d, d...)
	}
	c.dash = d
}

// LineDash returns the dash pattern.
func (c *Context) LineDash() []float64 { return slices.Clone(c.dash) }

// SetLineDashOffset shifts the dash pattern along the line.
func (c *Context) SetLineDashOffset(v float64) {
	c.before()
	if finite(v) {
		c.dashOffset = v
	}
}

// SetShadowColor sets the colour of shadows; transparent, the initial value,
// draws none.
func (c *Context) SetShadowColor(col color.Color) {
	c.before()
	if col != nil {
		c.shadow = color.NRGBAModel.Convert(col).(color.NRGBA)
	}
}

// maxBlur bounds blur radii, which cost memory around the shape.
const maxBlur = 256

// SetShadowBlur sets how soft shadows are.
func (c *Context) SetShadowBlur(v float64) {
	c.before()
	if v >= 0 && finite(v) {
		c.shadowBlur = v
	}
}

// SetShadowOffset places the shadow; the offset does not follow the transform.
func (c *Context) SetShadowOffset(x, y float64) {
	c.before()
	if finite(x, y) {
		c.shadowX, c.shadowY = x, y
	}
}

// BeginPath empties the current path.
func (c *Context) BeginPath() {
	c.before()
	c.path.Reset()
}

// ClosePath closes the current subpath.
func (c *Context) ClosePath() {
	c.before()
	c.path.Close()
}

// MoveTo starts a new subpath.
func (c *Context) MoveTo(x, y float64) {
	c.before()
	c.path.moveTo(c.m, x, y)
}

// LineTo adds a line.
func (c *Context) LineTo(x, y float64) {
	c.before()
	c.path.lineTo(c.m, x, y)
}

// QuadraticCurveTo adds a quadratic curve.
func (c *Context) QuadraticCurveTo(cx, cy, x, y float64) {
	c.before()
	c.path.quadTo(c.m, cx, cy, x, y)
}

// BezierCurveTo adds a cubic curve.
func (c *Context) BezierCurveTo(x1, y1, x2, y2, x, y float64) {
	c.before()
	c.path.cubicTo(c.m, x1, y1, x2, y2, x, y)
}

// Rect adds a closed rectangle.
func (c *Context) Rect(x, y, w, h float64) {
	c.before()
	c.path.rect(c.m, x, y, w, h)
}

// RoundRect adds a rounded rectangle, as Path.RoundRect does.
func (c *Context) RoundRect(x, y, w, h float64, radii ...Radius) {
	c.before()
	c.path.roundRect(c.m, x, y, w, h, radii)
}

// Arc adds a circular arc, as Path.Arc does.
func (c *Context) Arc(x, y, r, start, end float64, anticlockwise bool) {
	c.before()
	c.path.ellipse(c.m, x, y, r, r, 0, start, end, anticlockwise)
}

// Ellipse adds an elliptical arc, as Path.Ellipse does.
func (c *Context) Ellipse(x, y, rx, ry, rotation, start, end float64, anticlockwise bool) {
	c.before()
	c.path.ellipse(c.m, x, y, rx, ry, rotation, start, end, anticlockwise)
}

// ArcTo adds a corner arc, as Path.ArcTo does.
func (c *Context) ArcTo(x1, y1, x2, y2, r float64) {
	c.before()
	c.path.arcTo(c.m, x1, y1, x2, y2, r)
}

// Fill paints the inside of the current path.
func (c *Context) Fill(rule FillRule) {
	c.before()
	c.fillDevice(&c.path, rule, c.fill)
}

// Stroke paints a line along the current path.
func (c *Context) Stroke() {
	c.before()
	if inv, ok := c.m.Invert(); ok {
		c.strokeUser(&c.path, inv, c.stroke)
	}
}

// Clip narrows the drawing region to the inside of the current path, until a
// Restore brings back a wider one.
func (c *Context) Clip(rule FillRule) {
	c.before()
	c.clipDevice(&c.path, rule)
}

// FillPath is Fill for a Path, placed by the current transform.
func (c *Context) FillPath(p *Path, rule FillRule) {
	c.before()
	if p != nil {
		c.fillDevice(c.placed(p), rule, c.fill)
	}
}

// StrokePath is Stroke for a Path.
func (c *Context) StrokePath(p *Path) {
	c.before()
	if p != nil {
		c.strokeUser(p, Identity(), c.stroke)
	}
}

// ClipPath is Clip for a Path.
func (c *Context) ClipPath(p *Path, rule FillRule) {
	c.before()
	if p != nil {
		c.clipDevice(c.placed(p), rule)
	}
}

func (c *Context) placed(p *Path) *Path {
	q := &Path{}
	q.Add(p, c.m)
	return q
}

// IsPointInPath reports whether the bitmap point (x, y) is inside p, or inside
// the current path when p is nil. The transform places p but does not move the
// point.
func (c *Context) IsPointInPath(p *Path, x, y float64, rule FillRule) bool {
	if p == nil {
		p = &c.path
	} else {
		p = c.placed(p)
	}
	path, ok := p.image(Identity())
	if !ok || !finite(x, y) {
		return false
	}
	return covers(func(pm *oneimage.Pixmap, opts ...oneimage.DrawOption) error {
		return pm.FillPath(oneimage.SolidBrush(color.NRGBA{255, 255, 255, 255}), path, append(opts, oneimage.WithFillRule(rule.image()))...)
	}, Matrix{1, 0, 0, 1, 0.5 - x, 0.5 - y})
}

// IsPointInStroke reports whether the bitmap point (x, y) is inside the line
// Stroke would draw for p, or for the current path when p is nil.
func (c *Context) IsPointInStroke(p *Path, x, y float64) bool {
	to := Identity()
	if p == nil {
		inv, ok := c.m.Invert()
		if !ok {
			return false
		}
		p, to = &c.path, inv
	}
	path, ok := p.image(to)
	if !ok || !finite(x, y) {
		return false
	}
	pen, ok := c.pen(oneimage.SolidBrush(color.NRGBA{255, 255, 255, 255}))
	if !ok {
		return false
	}
	return covers(func(pm *oneimage.Pixmap, opts ...oneimage.DrawOption) error {
		return pm.StrokePath(pen, path, opts...)
	}, Matrix{1, 0, 0, 1, 0.5 - x, 0.5 - y}.Multiply(c.m))
}

// covers draws onto one pixel, without smoothing, and reports whether it was
// painted: the pixel's centre is the point asked about.
func covers(draw func(*oneimage.Pixmap, ...oneimage.DrawOption) error, m Matrix) bool {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	err := draw(pixmap(img), oneimage.WithoutAntialiasing(), oneimage.WithTransform(oneimage.Matrix3x2(m)))
	return err == nil && img.Pix[3] > 0
}

// FillRect paints a rectangle without touching the current path.
func (c *Context) FillRect(x, y, w, h float64) {
	c.before()
	if w == 0 || h == 0 {
		return
	}
	var p Path
	p.rect(c.m, x, y, w, h)
	c.fillDevice(&p, NonZero, c.fill)
}

// StrokeRect outlines a rectangle without touching the current path.
func (c *Context) StrokeRect(x, y, w, h float64) {
	c.before()
	if !finite(x, y, w, h) || (w == 0 && h == 0) {
		return
	}
	var p Path
	if w == 0 || h == 0 {
		p.MoveTo(x, y)
		p.LineTo(x+w, y+h)
	} else {
		p.MoveTo(x, y)
		p.LineTo(x+w, y)
		p.LineTo(x+w, y+h)
		p.LineTo(x, y+h)
		p.Close()
	}
	c.strokeUser(&p, Identity(), c.stroke)
}

// ClearRect makes a rectangle transparent (black on an opaque bitmap),
// without shadows or compositing, inside the clip.
func (c *Context) ClearRect(x, y, w, h float64) {
	c.before()
	var p Path
	p.rect(c.m, x, y, w, h)
	c.erase(&p)
}

// DrawFocusIfNeeded draws a focus ring along p, or along the current path when p
// is nil, if focused says the element the path stands for has the focus.
func (c *Context) DrawFocusIfNeeded(p *Path, focused bool) {
	c.before()
	if !focused {
		return
	}
	if p == nil {
		p = &c.path
	} else {
		p = c.placed(p)
	}
	ring := state{m: Identity(), alpha: 1, lineWidth: 5, cap: CapRound, join: JoinRound, miter: 10, clip: c.clip, clips: c.clips, filter: "none"}
	saved := c.state
	c.state = ring
	c.strokeUser(p, Identity(), Solid(color.NRGBA{16, 16, 16, 255}))
	c.state = saved
}

func init() {
	canvashook.Option = func(h canvashook.Host) any {
		return Option(func(c *Context) { c.fonts, c.changed, c.sync, c.resized = h.Fonts, h.Changed, h.Sync, h.Resized })
	}
	canvashook.Bitmap = func(v any) *image.NRGBA { return v.(*Context).img }
}
