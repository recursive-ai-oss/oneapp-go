package canvas

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"recursiveai.org/go/onehtml/css"
)

// Paint is what a context fills or strokes with: a colour (Solid), a Gradient
// or a Pattern.
type Paint interface {
	// shade returns the straight-alpha colour at a point of user space.
	shade(x, y float64) [4]float32
}

type solid color.NRGBA

// Solid is the paint of one colour. A nil colour is transparent.
func Solid(c color.Color) Paint {
	if c == nil {
		return solid{}
	}
	return solid(color.NRGBAModel.Convert(c).(color.NRGBA))
}

func (s solid) shade(float64, float64) [4]float32 { return unit(color.NRGBA(s)) }

func unit(c color.NRGBA) [4]float32 {
	return [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
}

type gradientKind uint8

const (
	linear gradientKind = iota
	radial
	conic
)

type stop struct {
	at float64
	c  [4]float32 // premultiplied
}

// Gradient paints colours that change along a line, between two circles or
// round a point. Like the browser's object it is live: a stop added after the
// gradient was made the fill or stroke style applies to what is drawn next.
type Gradient struct {
	kind  gradientKind
	p     [6]float64
	stops []stop
	added []ColorStop // the stops as given, in the order added
}

// maxStops bounds the colour stops of one gradient.
const maxStops = 1024

// NewLinearGradient runs from (x0, y0) to (x1, y1).
func NewLinearGradient(x0, y0, x1, y1 float64) *Gradient {
	return &Gradient{kind: linear, p: [6]float64{x0, y0, x1, y1}}
}

// NewRadialGradient runs from the circle at (x0, y0) of radius r0 to the one at
// (x1, y1) of radius r1.
func NewRadialGradient(x0, y0, r0, x1, y1, r1 float64) *Gradient {
	return &Gradient{kind: radial, p: [6]float64{x0, y0, r0, x1, y1, r1}}
}

// NewConicGradient turns once round (x, y), clockwise from the angle start in
// radians, zero being the x axis.
func NewConicGradient(start, x, y float64) *Gradient {
	return &Gradient{kind: conic, p: [6]float64{x, y, start}}
}

// ErrStop reports a colour stop outside 0 to 1, or one too many.
var ErrStop = errors.New("canvas: invalid colour stop")

// AddColorStop puts a colour at offset, 0 at the start and 1 at the end. Stops
// at the same offset keep the order they were added in.
func (g *Gradient) AddColorStop(offset float64, c color.Color) error {
	if !(offset >= 0 && offset <= 1) || len(g.stops) >= maxStops || c == nil {
		return fmt.Errorf("%w: offset %v", ErrStop, offset)
	}
	v := unit(color.NRGBAModel.Convert(c).(color.NRGBA))
	for i := range 3 {
		v[i] *= v[3]
	}
	i := len(g.stops)
	for i > 0 && g.stops[i-1].at > offset {
		i--
	}
	g.stops = slices.Insert(g.stops, i, stop{offset, v})
	g.added = append(g.added, ColorStop{offset, color.NRGBAModel.Convert(c).(color.NRGBA)})
	return nil
}

func (g *Gradient) shade(x, y float64) [4]float32 {
	if len(g.stops) == 0 {
		return [4]float32{}
	}
	var t float64
	p := g.p
	switch g.kind {
	case linear:
		dx, dy := p[2]-p[0], p[3]-p[1]
		l := dx*dx + dy*dy
		if l == 0 {
			return [4]float32{}
		}
		t = ((x-p[0])*dx + (y-p[1])*dy) / l
	case radial:
		// The largest t whose circle holds the point and has a radius that
		// is not negative (HTML Standard, createRadialGradient).
		x0, y0, r0 := p[0], p[1], p[2]
		cx, cy, dr := p[3]-x0, p[4]-y0, p[5]-r0
		px, py := x-x0, y-y0
		a := cx*cx + cy*cy - dr*dr
		b := px*cx + py*cy + r0*dr
		c := px*px + py*py - r0*r0
		if math.Abs(a) < 1e-9 {
			if b == 0 {
				return [4]float32{}
			}
			t = c / (2 * b)
			if r0+t*dr < 0 {
				return [4]float32{}
			}
		} else {
			d := b*b - a*c
			if d < 0 {
				return [4]float32{}
			}
			s := math.Sqrt(d)
			t = max((b+s)/a, (b-s)/a)
			if r0+t*dr < 0 {
				t = min((b+s)/a, (b-s)/a)
				if r0+t*dr < 0 {
					return [4]float32{}
				}
			}
		}
	case conic:
		t = (math.Atan2(y-p[1], x-p[0]) - p[2]) / (2 * math.Pi)
		t -= math.Floor(t)
	}
	return g.at(t)
}

func (g *Gradient) at(t float64) [4]float32 {
	s := g.stops
	i := 0
	for i < len(s) && s[i].at <= t {
		i++
	}
	var c [4]float32
	switch {
	case i == 0:
		c = s[0].c
	case i == len(s):
		c = s[i-1].c
	default:
		f := float32((t - s[i-1].at) / (s[i].at - s[i-1].at))
		for k := range 4 {
			c[k] = s[i-1].c[k] + (s[i].c[k]-s[i-1].c[k])*f
		}
	}
	if c[3] > 0 {
		for k := range 3 {
			c[k] = min(c[k]/c[3], 1)
		}
	}
	return c
}

// Repetition says which way a pattern repeats.
type Repetition uint8

// The repetitions of createPattern.
const (
	Repeat Repetition = iota
	RepeatX
	RepeatY
	NoRepeat
)

// Pattern paints with a picture. The picture is copied when the pattern is
// made; SetTransform may change how it lies afterwards, and applies to what is
// drawn next.
type Pattern struct {
	src    *image.RGBA
	rep    Repetition
	inv    Matrix
	ok     bool
	smooth bool // set from the context while drawing
}

// ErrImage reports a picture that is missing, empty or too large.
var ErrImage = errors.New("canvas: unusable image")

// NewPattern makes a pattern of img, its top left corner at the origin of user
// space.
func NewPattern(img image.Image, rep Repetition) (*Pattern, error) {
	src, err := premultiplied(img, image.Rectangle{})
	if err != nil {
		return nil, err
	}
	return &Pattern{src: src, rep: rep, inv: Identity(), ok: true}, nil
}

// SetTransform places the pattern's picture in user space.
func (p *Pattern) SetTransform(m Matrix) { p.inv, p.ok = m.Invert() }

func (p *Pattern) shade(x, y float64) [4]float32 {
	if !p.ok {
		return [4]float32{}
	}
	u, v := p.inv.Apply(x, y)
	w, h := float64(p.src.Rect.Dx()), float64(p.src.Rect.Dy())
	rx := p.rep == Repeat || p.rep == RepeatX
	ry := p.rep == Repeat || p.rep == RepeatY
	if !rx && (u < 0 || u >= w) || !ry && (v < 0 || v >= h) {
		return [4]float32{}
	}
	return sample(p.src, p.src.Rect, u, v, p.smooth, rx, ry)
}

// premultiplied copies the part r of img (all of it when r is empty) into an
// image whose origin is (0, 0).
func premultiplied(img image.Image, r image.Rectangle) (*image.RGBA, error) {
	if img == nil {
		return nil, ErrImage
	}
	if r.Empty() {
		r = img.Bounds()
	}
	if r.Empty() || !sizeOK(r.Dx(), r.Dy()) {
		return nil, ErrImage
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Rect, img, r.Min, draw.Src)
	return out, nil
}

// sample reads the picture at (u, v) in its own pixels and returns straight
// alpha. Outside clamp, coordinates stop at its edge or wrap.
func sample(src *image.RGBA, clamp image.Rectangle, u, v float64, smooth, wrapX, wrapY bool) [4]float32 {
	if !finite(u, v) || math.Abs(u) > 1e12 || math.Abs(v) > 1e12 {
		return [4]float32{}
	}
	at := func(x, y int) []uint8 {
		x, y = fold(x, clamp.Min.X, clamp.Max.X, wrapX), fold(y, clamp.Min.Y, clamp.Max.Y, wrapY)
		i := src.PixOffset(x, y)
		return src.Pix[i : i+4 : i+4]
	}
	var c [4]float32
	if !smooth {
		p := at(int(math.Floor(u)), int(math.Floor(v)))
		for k := range 4 {
			c[k] = float32(p[k]) / 255
		}
	} else {
		u, v = u-0.5, v-0.5
		x, y := int(math.Floor(u)), int(math.Floor(v))
		fx, fy := float32(u-math.Floor(u)), float32(v-math.Floor(v))
		p00, p10, p01, p11 := at(x, y), at(x+1, y), at(x, y+1), at(x+1, y+1)
		for k := range 4 {
			a := float32(p00[k]) + (float32(p10[k])-float32(p00[k]))*fx
			b := float32(p01[k]) + (float32(p11[k])-float32(p01[k]))*fx
			c[k] = (a + (b-a)*fy) / 255
		}
	}
	if c[3] > 0 {
		for k := range 3 {
			c[k] = min(c[k]/c[3], 1)
		}
	}
	return c
}

func fold(x, lo, hi int, wrap bool) int {
	if wrap {
		n := hi - lo
		return lo + ((x-lo)%n+n)%n
	}
	return max(lo, min(x, hi-1))
}

// ErrColor reports text that is not a CSS colour.
var ErrColor = errors.New("canvas: not a CSS colour")

// ParseColor reads a CSS colour (CSS Color 4 and 5): a name, #rgb and its
// longer forms, rgb(), hsl() and the other colour functions. "currentcolor" is
// black, as it is for a canvas that is not in a document.
func ParseColor(s string) (color.NRGBA, error) {
	c, err := css.ParseColor(s)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("%w: %.40q", ErrColor, s)
	}
	if c.IsCurrentColor() {
		return color.NRGBA{A: 255}, nil
	}
	return c.NRGBA(), nil
}
