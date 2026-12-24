package canvas

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

var white = color.NRGBA{255, 255, 255, 255}

func colorNRGBA(s solid) color.NRGBA { return color.NRGBA(s) }

type filterFunc struct {
	name   string
	v      float64 // the amount, radius in pixels or angle in radians
	dx, dy float64 // drop-shadow
	color  color.NRGBA
}

// ErrFilter reports a filter list that is not valid.
var ErrFilter = errors.New("canvas: invalid filter")

const (
	maxFilterText  = 4096
	maxFilterFuncs = 16
	// maxReach bounds how far outside a shape a whole filter list is followed,
	// and so the memory its layer takes.
	maxReach = 768
)

// SetFilter sets the filter applied to what is drawn, written as the CSS filter
// property is (Filter Effects Level 1): "none", or blur(), brightness(),
// contrast(), drop-shadow(), grayscale(), hue-rotate(), invert(), opacity(),
// saturate(), sepia() and url(), which changes nothing. Lengths are bitmap
// pixels. A string that is not valid leaves the filter as it was.
func (c *Context) SetFilter(s string) error {
	c.before()
	// A device parses the filter itself; this only checks it.
	colors := func(v string) (color.NRGBA, error) {
		if c.dev != nil {
			if !c.dev.validColor(v) {
				return color.NRGBA{}, ErrFilter
			}
			return color.NRGBA{}, nil
		}
		return c.set.color(v)
	}
	f, err := parseFilter(s, colors)
	if err != nil {
		return err
	}
	c.filter, c.filters = strings.TrimSpace(s), f
	return nil
}

// Filter returns the filter in force.
func (c *Context) Filter() string { return c.filter }

func parseFilter(s string, colors func(string) (color.NRGBA, error)) ([]filterFunc, error) {
	s = strings.TrimSpace(s)
	bad := func() ([]filterFunc, error) { return nil, fmt.Errorf("%w: %.60q", ErrFilter, s) }
	if strings.EqualFold(s, "none") {
		return nil, nil
	}
	if s == "" || len(s) > maxFilterText {
		return bad()
	}
	var out []filterFunc
	rest := s
	for n := 0; rest != ""; n++ {
		open := strings.IndexByte(rest, '(')
		if open <= 0 || n >= maxFilterFuncs {
			return bad()
		}
		name := strings.ToLower(rest[:open])
		depth, end := 0, -1
		for i := open; i < len(rest) && end < 0; i++ {
			switch rest[i] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					end = i
				}
			}
		}
		if end < 0 {
			return bad()
		}
		arg := strings.TrimSpace(rest[open+1 : end])
		rest = strings.TrimSpace(rest[end+1:])
		f := filterFunc{name: name}
		ok := true
		switch name {
		case "url":
			continue
		case "blur":
			if arg != "" {
				f.v, ok = length(arg)
				ok = ok && f.v >= 0
			}
		case "hue-rotate":
			if arg != "" {
				f.v, ok = angle(arg)
			}
		case "brightness", "contrast", "grayscale", "invert", "opacity", "saturate", "sepia":
			f.v = 1
			if arg != "" {
				f.v, ok = amount(arg)
			}
			if name == "grayscale" || name == "invert" || name == "opacity" || name == "sepia" {
				f.v = min(f.v, 1)
			}
		case "drop-shadow":
			ok = dropShadow(&f, arg, colors)
		default:
			return bad()
		}
		if !ok {
			return bad()
		}
		out = append(out, f)
	}
	return out, nil
}

func number(s string) (float64, bool) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && finite(v) && !strings.ContainsAny(s, "xXpP_")
}

func length(s string) (float64, bool) {
	l := strings.ToLower(s)
	if t, ok := strings.CutSuffix(l, "px"); ok {
		return number(t)
	}
	v, ok := number(l)
	return v, ok && v == 0
}

func amount(s string) (float64, bool) {
	t, pct := strings.CutSuffix(s, "%")
	v, ok := number(t)
	if pct {
		v /= 100
	}
	return v, ok && v >= 0
}

func angle(s string) (float64, bool) {
	l := strings.ToLower(s)
	for _, u := range []struct {
		unit string
		k    float64
	}{{"deg", math.Pi / 180}, {"grad", math.Pi / 200}, {"rad", 1}, {"turn", 2 * math.Pi}} {
		if t, ok := strings.CutSuffix(l, u.unit); ok {
			v, ok := number(t)
			return v * u.k, ok
		}
	}
	v, ok := number(l)
	return v, ok && v == 0
}

// dropShadow reads two or three lengths and an optional colour, before or
// after them.
func dropShadow(f *filterFunc, arg string, colors func(string) (color.NRGBA, error)) bool {
	var words []string
	depth, start := 0, 0
	for i := 0; i <= len(arg); i++ {
		if i == len(arg) || depth == 0 && (arg[i] == ' ' || arg[i] == '\t' || arg[i] == '\n') {
			if i > start {
				words = append(words, arg[start:i])
			}
			start = i + 1
		} else if arg[i] == '(' {
			depth++
		} else if arg[i] == ')' {
			depth--
		}
	}
	var lens []float64
	f.color = color.NRGBA{A: 255}
	colored := false
	for _, w := range words {
		if v, ok := length(w); ok {
			lens = append(lens, v)
			continue
		}
		c, err := colors(w)
		if err != nil || colored {
			return false
		}
		f.color, colored = c, true
	}
	if len(lens) < 2 || len(lens) > 3 || len(lens) == 3 && lens[2] < 0 {
		return false
	}
	f.dx, f.dy = lens[0], lens[1]
	if len(lens) == 3 {
		f.v = lens[2]
	}
	return true
}

// filterReach is how far outside a shape its filters can see or paint.
func filterReach(fs []filterFunc) int {
	n := 0.0
	for _, f := range fs {
		switch f.name {
		case "blur":
			n += 3 * min(f.v, maxBlur)
		case "drop-shadow":
			n += 3*min(f.v, maxBlur)/2 + max(math.Abs(f.dx), math.Abs(f.dy))
		}
	}
	return int(math.Ceil(min(n, maxReach)))
}

// applyFilters runs the functions in order over a layer.
func applyFilters(img *image.NRGBA, fs []filterFunc) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	// Work premultiplied, so that blurring mixes no colour from clear pixels.
	p := make([]float32, w*h*4)
	for i := 0; i < len(p); i += 4 {
		a := float32(img.Pix[i+3]) / 255
		p[i], p[i+1], p[i+2], p[i+3] = float32(img.Pix[i])/255*a, float32(img.Pix[i+1])/255*a, float32(img.Pix[i+2])/255*a, a
	}
	for _, f := range fs {
		switch f.name {
		case "blur":
			blur(p, w, h, 4, min(f.v, maxBlur))
		case "drop-shadow":
			shadow := make([]float32, w*h)
			dx, dy := int(math.Round(max(-4096, min(f.dx, 4096)))), int(math.Round(max(-4096, min(f.dy, 4096))))
			for y := max(0, dy); y < min(h, h+dy); y++ {
				for x := max(0, dx); x < min(w, w+dx); x++ {
					shadow[y*w+x] = p[((y-dy)*w+x-dx)*4+3]
				}
			}
			blur(shadow, w, h, 1, min(f.v, maxBlur)/2)
			c := unit(f.color)
			for i, s := range shadow {
				under := s * c[3] * (1 - p[i*4+3])
				p[i*4] += c[0] * under
				p[i*4+1] += c[1] * under
				p[i*4+2] += c[2] * under
				p[i*4+3] += under
			}
		default:
			colorFilter(p, f)
		}
	}
	for i := 0; i < len(p); i += 4 {
		a := max(0, min(p[i+3], 1))
		for k := range 3 {
			v := float32(0)
			if a > 0 {
				v = max(0, min(p[i+k]/a, 1))
			}
			img.Pix[i+k] = uint8(v*255 + 0.5)
		}
		img.Pix[i+3] = uint8(a*255 + 0.5)
	}
	return img
}

// colorFilter applies the per-pixel functions with the matrices of Filter
// Effects 1, on straight colour.
func colorFilter(p []float32, f filterFunc) {
	v := float32(f.v)
	var m [9]float32
	matrix := false
	switch f.name {
	case "grayscale", "saturate":
		s := v
		if f.name == "grayscale" {
			s = 1 - v
		}
		m = [9]float32{
			0.213 + 0.787*s, 0.715 - 0.715*s, 0.072 - 0.072*s,
			0.213 - 0.213*s, 0.715 + 0.285*s, 0.072 - 0.072*s,
			0.213 - 0.213*s, 0.715 - 0.715*s, 0.072 + 0.928*s,
		}
		matrix = true
	case "sepia":
		s := 1 - v
		m = [9]float32{
			0.393 + 0.607*s, 0.769 - 0.769*s, 0.189 - 0.189*s,
			0.349 - 0.349*s, 0.686 + 0.314*s, 0.168 - 0.168*s,
			0.272 - 0.272*s, 0.534 - 0.534*s, 0.131 + 0.869*s,
		}
		matrix = true
	case "hue-rotate":
		sin, cos := math.Sincos(f.v)
		s, c := float32(sin), float32(cos)
		m = [9]float32{
			0.213 + c*0.787 - s*0.213, 0.715 - c*0.715 - s*0.715, 0.072 - c*0.072 + s*0.928,
			0.213 - c*0.213 + s*0.143, 0.715 + c*0.285 + s*0.140, 0.072 - c*0.072 - s*0.283,
			0.213 - c*0.213 - s*0.787, 0.715 - c*0.715 + s*0.715, 0.072 + c*0.928 + s*0.072,
		}
		matrix = true
	}
	for i := 0; i < len(p); i += 4 {
		a := p[i+3]
		if a <= 0 {
			continue
		}
		if f.name == "opacity" {
			for k := range 4 {
				p[i+k] *= v
			}
			continue
		}
		r, g, b := p[i]/a, p[i+1]/a, p[i+2]/a
		if matrix {
			r, g, b = m[0]*r+m[1]*g+m[2]*b, m[3]*r+m[4]*g+m[5]*b, m[6]*r+m[7]*g+m[8]*b
		} else {
			fn := func(x float32) float32 {
				switch f.name {
				case "brightness":
					return x * v
				case "contrast":
					return (x-0.5)*v + 0.5
				}
				return x*(1-2*v) + v // invert
			}
			r, g, b = fn(r), fn(g), fn(b)
		}
		p[i], p[i+1], p[i+2] = max(0, min(r, 1))*a, max(0, min(g, 1))*a, max(0, min(b, 1))*a
	}
}
