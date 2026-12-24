package canvas

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"recursiveai.org/go/oneimage"
)

// Matrix is an affine transform [a b c d e f], as CSS matrix() and the
// setTransform of the HTML canvas write it: x' = a*x + c*y + e and
// y' = b*x + d*y + f.
type Matrix [6]float64

// Det returns the determinant: the factor areas are scaled by, 0 when the
// matrix has no inverse.
func (m Matrix) Det() float64 { return m[0]*m[3] - m[1]*m[2] }

// IsFinite reports whether no element is infinite or NaN.
func (m Matrix) IsFinite() bool { return finite(m[:]...) }

// Identity returns the matrix that changes nothing.
func Identity() Matrix { return Matrix{1, 0, 0, 1, 0, 0} }

// Multiply returns m * n: n is applied to a point first, then m.
func (m Matrix) Multiply(n Matrix) Matrix {
	return Matrix{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

// Apply maps the point (x, y).
func (m Matrix) Apply(x, y float64) (float64, float64) {
	return m[0]*x + m[2]*y + m[4], m[1]*x + m[3]*y + m[5]
}

// Invert returns the inverse of m, and false when m has none.
func (m Matrix) Invert() (Matrix, bool) {
	det := m[0]*m[3] - m[1]*m[2]
	if det == 0 || !finite(det) || !finite(1/det) {
		return Matrix{}, false
	}
	r := Matrix{m[3] / det, -m[1] / det, -m[2] / det, m[0] / det}
	r[4] = -(r[0]*m[4] + r[2]*m[5])
	r[5] = -(r[1]*m[4] + r[3]*m[5])
	return r, finite(r[0], r[1], r[2], r[3], r[4], r[5])
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

const (
	verbMove = iota
	verbLine
	verbCubic
	verbClose
)

type segment struct {
	verb byte
	p    [6]float64 // the end point is last: p[0:2] for move and line, p[4:6] for cubic
}

// maxSegments bounds one path; further operations are ignored.
const maxSegments = 1 << 20

// Path is a reusable outline, the Path2D of the HTML Standard. The zero value
// is an empty path. Methods ignore calls with an argument that is not finite,
// as the standard requires, and calls past about a million segments.
type Path struct {
	segs   []segment
	start  [2]float64 // of the current subpath
	cur    [2]float64
	open   bool // there is a current subpath
	closed bool // the last operation closed it
}

// Reset empties the path.
func (p *Path) Reset() { *p = Path{segs: p.segs[:0]} }

// Empty reports whether the path has no operations.
func (p *Path) Empty() bool { return len(p.segs) == 0 }

func (p *Path) push(s segment) bool {
	if len(p.segs) >= maxSegments {
		return false
	}
	p.segs = append(p.segs, s)
	return true
}

// The lower-case methods take points already transformed.

func (p *Path) move(x, y float64) {
	if p.push(segment{verb: verbMove, p: [6]float64{x, y}}) {
		p.start, p.cur, p.open, p.closed = [2]float64{x, y}, [2]float64{x, y}, true, false
	}
}

// ensure starts a subpath at (x, y) when there is none.
func (p *Path) ensure(x, y float64) {
	switch {
	case !p.open:
		p.move(x, y)
	case p.closed:
		p.move(p.start[0], p.start[1])
	}
}

func (p *Path) line(x, y float64) {
	if !p.open {
		p.move(x, y)
		return
	}
	p.ensure(x, y)
	if p.push(segment{verb: verbLine, p: [6]float64{x, y}}) {
		p.cur = [2]float64{x, y}
	}
}

func (p *Path) cubic(x1, y1, x2, y2, x, y float64) {
	p.ensure(x1, y1)
	if p.push(segment{verb: verbCubic, p: [6]float64{x1, y1, x2, y2, x, y}}) {
		p.cur = [2]float64{x, y}
	}
}

// Close closes the current subpath.
func (p *Path) Close() {
	if p.open && !p.closed && p.push(segment{verb: verbClose}) {
		p.closed, p.cur = true, p.start
	}
}

// The methods below take a matrix, so that the context's current path and a
// Path share them: points are given in user space and stored transformed.

func (p *Path) moveTo(m Matrix, x, y float64) {
	if finite(x, y) {
		p.move(m.Apply(x, y))
	}
}

func (p *Path) lineTo(m Matrix, x, y float64) {
	if finite(x, y) {
		p.line(m.Apply(x, y))
	}
}

func (p *Path) cubicTo(m Matrix, x1, y1, x2, y2, x, y float64) {
	if !finite(x1, y1, x2, y2, x, y) {
		return
	}
	x1, y1 = m.Apply(x1, y1)
	x2, y2 = m.Apply(x2, y2)
	x, y = m.Apply(x, y)
	p.cubic(x1, y1, x2, y2, x, y)
}

func (p *Path) quadTo(m Matrix, cx, cy, x, y float64) {
	if !finite(cx, cy, x, y) {
		return
	}
	cx, cy = m.Apply(cx, cy)
	x, y = m.Apply(x, y)
	p.ensure(cx, cy)
	x0, y0 := p.cur[0], p.cur[1]
	p.cubic(x0+2.0/3*(cx-x0), y0+2.0/3*(cy-y0), x+2.0/3*(cx-x), y+2.0/3*(cy-y), x, y)
}

func (p *Path) rect(m Matrix, x, y, w, h float64) {
	if !finite(x, y, w, h) {
		return
	}
	p.moveTo(m, x, y)
	p.lineTo(m, x+w, y)
	p.lineTo(m, x+w, y+h)
	p.lineTo(m, x, y+h)
	p.Close()
	p.moveTo(m, x, y)
}

// ellipse adds an elliptical arc as the HTML Standard's ellipse() does:
// angles in radians, clockwise from the x axis unless anticlockwise.
func (p *Path) ellipse(m Matrix, x, y, rx, ry, rotation, start, end float64, anticlockwise bool) {
	if !finite(x, y, rx, ry, rotation, start, end) || rx < 0 || ry < 0 {
		return
	}
	const tau = 2 * math.Pi
	sweep := end - start
	switch {
	case !anticlockwise && sweep >= tau:
		sweep = tau
	case anticlockwise && sweep <= -tau:
		sweep = -tau
	default:
		sweep = math.Mod(sweep, tau)
		if !anticlockwise && sweep < 0 {
			sweep += tau
		} else if anticlockwise && sweep > 0 {
			sweep -= tau
		}
	}
	// e maps the unit circle onto the ellipse.
	s, c := math.Sincos(rotation)
	e := m.Multiply(Matrix{c * rx, s * rx, -s * ry, c * ry, x, y})
	s0, c0 := math.Sincos(start)
	sx, sy := e.Apply(c0, s0)
	if p.open {
		p.line(sx, sy)
	} else {
		p.move(sx, sy)
	}
	n := int(math.Ceil(math.Abs(sweep) / (math.Pi / 2)))
	if n == 0 {
		return
	}
	d := sweep / float64(n)
	k := 4.0 / 3 * math.Tan(d/4)
	a := start
	for range n {
		s1, c1 := math.Sincos(a)
		s2, c2 := math.Sincos(a + d)
		x1, y1 := e.Apply(c1-k*s1, s1+k*c1)
		x2, y2 := e.Apply(c2+k*s2, s2-k*c2)
		x3, y3 := e.Apply(c2, s2)
		p.cubic(x1, y1, x2, y2, x3, y3)
		a += d
	}
}

func (p *Path) arcTo(m Matrix, x1, y1, x2, y2, r float64) {
	if !finite(x1, y1, x2, y2, r) || r < 0 {
		return
	}
	if !p.open {
		p.moveTo(m, x1, y1)
	}
	inv, ok := m.Invert()
	if !ok {
		return
	}
	x0, y0 := inv.Apply(p.cur[0], p.cur[1])
	ax, ay, bx, by := x0-x1, y0-y1, x2-x1, y2-y1
	la, lb := math.Hypot(ax, ay), math.Hypot(bx, by)
	cross := ax*by - ay*bx
	if la == 0 || lb == 0 || r == 0 || math.Abs(cross) <= 1e-9*la*lb {
		p.lineTo(m, x1, y1)
		return
	}
	ax, ay, bx, by = ax/la, ay/la, bx/lb, by/lb
	half := math.Acos(max(-1, min(1, ax*bx+ay*by))) / 2
	d := r / math.Tan(half) // from the corner to each tangent point
	t0x, t0y := x1+ax*d, y1+ay*d
	t1x, t1y := x1+bx*d, y1+by*d
	h := r / math.Sin(half)
	ux, uy := ax+bx, ay+by
	l := math.Hypot(ux, uy)
	cx, cy := x1+ux/l*h, y1+uy/l*h
	p.ellipse(m, cx, cy, r, r, 0, math.Atan2(t0y-cy, t0x-cx), math.Atan2(t1y-cy, t1x-cx), cross > 0)
}

// Radius is the corner of a rounded rectangle: the two half axes of its
// quarter ellipse.
// X and Y are the two radii in canvas pixels.
type Radius struct{ X, Y float64 }

func (p *Path) roundRect(m Matrix, x, y, w, h float64, radii []Radius) {
	if !finite(x, y, w, h) || len(radii) > 4 {
		return
	}
	for _, r := range radii {
		if !finite(r.X, r.Y) || r.X < 0 || r.Y < 0 {
			return
		}
	}
	// Corners clockwise from the top left (HTML Standard, roundRect steps).
	var tl, tr, br, bl Radius
	switch len(radii) {
	case 1:
		tl, tr, br, bl = radii[0], radii[0], radii[0], radii[0]
	case 2:
		tl, br, tr, bl = radii[0], radii[0], radii[1], radii[1]
	case 3:
		tl, tr, bl, br = radii[0], radii[1], radii[1], radii[2]
	case 4:
		tl, tr, br, bl = radii[0], radii[1], radii[2], radii[3]
	}
	if w < 0 {
		x, w = x+w, -w
		tl, tr, bl, br = tr, tl, br, bl
	}
	if h < 0 {
		y, h = y+h, -h
		tl, bl, tr, br = bl, tl, br, tr
	}
	scale := 1.0
	for _, v := range [...][2]float64{{w, tl.X + tr.X}, {w, bl.X + br.X}, {h, tl.Y + bl.Y}, {h, tr.Y + br.Y}} {
		if v[1] > v[0] {
			scale = min(scale, v[0]/v[1])
		}
	}
	for _, r := range []*Radius{&tl, &tr, &br, &bl} {
		r.X, r.Y = r.X*scale, r.Y*scale
	}
	const q = math.Pi / 2
	p.moveTo(m, x+tl.X, y)
	p.lineTo(m, x+w-tr.X, y)
	p.ellipse(m, x+w-tr.X, y+tr.Y, tr.X, tr.Y, 0, -q, 0, false)
	p.lineTo(m, x+w, y+h-br.Y)
	p.ellipse(m, x+w-br.X, y+h-br.Y, br.X, br.Y, 0, 0, q, false)
	p.lineTo(m, x+bl.X, y+h)
	p.ellipse(m, x+bl.X, y+h-bl.Y, bl.X, bl.Y, 0, q, 2*q, false)
	p.lineTo(m, x, y+tl.Y)
	p.ellipse(m, x+tl.X, y+tl.Y, tl.X, tl.Y, 0, 2*q, 3*q, false)
	p.Close()
	p.moveTo(m, x, y)
}

// MoveTo starts a new subpath at (x, y).
func (p *Path) MoveTo(x, y float64) { p.moveTo(Identity(), x, y) }

// LineTo adds a line to (x, y).
func (p *Path) LineTo(x, y float64) { p.lineTo(Identity(), x, y) }

// QuadraticCurveTo adds a quadratic curve with the control point (cx, cy).
func (p *Path) QuadraticCurveTo(cx, cy, x, y float64) { p.quadTo(Identity(), cx, cy, x, y) }

// BezierCurveTo adds a cubic curve.
func (p *Path) BezierCurveTo(x1, y1, x2, y2, x, y float64) {
	p.cubicTo(Identity(), x1, y1, x2, y2, x, y)
}

// Rect adds a closed rectangle.
func (p *Path) Rect(x, y, w, h float64) { p.rect(Identity(), x, y, w, h) }

// RoundRect adds a closed rectangle with rounded corners. radii holds 1 to 4
// corners, assigned as CSS border-radius assigns them; none means square.
func (p *Path) RoundRect(x, y, w, h float64, radii ...Radius) {
	p.roundRect(Identity(), x, y, w, h, radii)
}

// Arc adds a circular arc around (x, y) from start to end, in radians
// clockwise from the x axis, or the other way round with anticlockwise. A
// negative radius is ignored.
func (p *Path) Arc(x, y, r, start, end float64, anticlockwise bool) {
	p.ellipse(Identity(), x, y, r, r, 0, start, end, anticlockwise)
}

// Ellipse is Arc for an ellipse with half axes rx and ry turned by rotation.
func (p *Path) Ellipse(x, y, rx, ry, rotation, start, end float64, anticlockwise bool) {
	p.ellipse(Identity(), x, y, rx, ry, rotation, start, end, anticlockwise)
}

// ArcTo adds the arc of radius r that touches the lines from the current point
// to (x1, y1) and from (x1, y1) to (x2, y2).
func (p *Path) ArcTo(x1, y1, x2, y2, r float64) { p.arcTo(Identity(), x1, y1, x2, y2, r) }

// Len reports the number of operations in the path: moves, lines, curves and
// closes. An arc counts as the curves that make it.
func (p *Path) Len() int { return len(p.segs) }

// Add appends q transformed by m.
func (p *Path) Add(q *Path, m Matrix) {
	if q == nil || !finite(m[0], m[1], m[2], m[3], m[4], m[5]) {
		return
	}
	for _, s := range append([]segment(nil), q.segs...) {
		switch s.verb {
		case verbMove:
			p.move(m.Apply(s.p[0], s.p[1]))
		case verbLine:
			p.line(m.Apply(s.p[0], s.p[1]))
		case verbCubic:
			p.cubicTo(m, s.p[0], s.p[1], s.p[2], s.p[3], s.p[4], s.p[5])
		case verbClose:
			p.Close()
		}
	}
}

// image converts the path, transformed by m, to the rasterizer's form.
func (p *Path) image(m Matrix) (oneimage.Path, bool) {
	var b oneimage.PathBuilder
	n := 0
	for _, s := range p.segs {
		switch s.verb {
		case verbMove:
			x, y := m.Apply(s.p[0], s.p[1])
			b.MoveTo(x, y)
		case verbLine:
			x, y := m.Apply(s.p[0], s.p[1])
			b.LineTo(x, y)
			n++
		case verbCubic:
			x1, y1 := m.Apply(s.p[0], s.p[1])
			x2, y2 := m.Apply(s.p[2], s.p[3])
			x, y := m.Apply(s.p[4], s.p[5])
			b.CubicTo(x1, y1, x2, y2, x, y)
			n++
		case verbClose:
			b.Close()
			n++
		}
	}
	if n == 0 {
		return oneimage.Path{}, false
	}
	out, err := b.Path()
	return out, err == nil
}

// bounds is the box of the path's points and control points.
func (p *Path) bounds() (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range p.segs {
		n := 0
		switch s.verb {
		case verbMove, verbLine:
			n = 2
		case verbCubic:
			n = 6
		}
		for i := 0; i < n; i += 2 {
			x0, y0 = min(x0, s.p[i]), min(y0, s.p[i+1])
			x1, y1 = max(x1, s.p[i]), max(y1, s.p[i+1])
		}
	}
	return
}

// ErrPathData reports SVG path data that is not wholly valid.
var ErrPathData = errors.New("canvas: invalid path data")

// maxPathData bounds the text ParsePath reads.
const maxPathData = 1 << 20

// ParsePath reads SVG path data (SVG 2 section 9.3), as new Path2D(d) does.
// When the data goes wrong part way, the path holds what came before the error
// and the error wraps ErrPathData.
func ParsePath(data string) (*Path, error) {
	p := &Path{}
	if len(data) > maxPathData {
		return p, fmt.Errorf("%w: over %d bytes", ErrPathData, maxPathData)
	}
	s := pathScanner{s: data}
	var cmd byte
	var cx, cy, sx, sy float64 // current point and subpath start
	var lastC, lastQ [2]float64
	var prev byte
	first := true
	for {
		s.space()
		if s.i >= len(s.s) {
			return p, nil
		}
		at := s.i
		if c := s.s[s.i]; isCommand(c) {
			cmd = c
			s.i++
		} else if cmd == 0 || cmd|0x20 == 'z' {
			return p, fmt.Errorf("%w: unexpected %q at offset %d", ErrPathData, c, at)
		}
		if first && cmd|0x20 != 'm' {
			return p, fmt.Errorf("%w: it must start with a move", ErrPathData)
		}
		first = false
		rel := cmd >= 'a'
		var a [7]float64
		n := map[byte]int{'m': 2, 'l': 2, 'h': 1, 'v': 1, 'c': 6, 's': 4, 'q': 4, 't': 2, 'a': 7, 'z': 0}[cmd|0x20]
		for i := range n {
			var ok bool
			if cmd|0x20 == 'a' && (i == 3 || i == 4) {
				a[i], ok = s.flag()
			} else {
				a[i], ok = s.number()
			}
			if !ok {
				return p, fmt.Errorf("%w: a number is missing at offset %d", ErrPathData, s.i)
			}
		}
		ox, oy := 0.0, 0.0
		if rel {
			ox, oy = cx, cy
		}
		lower := cmd | 0x20
		switch lower {
		case 'm':
			cx, cy = ox+a[0], oy+a[1]
			sx, sy = cx, cy
			p.MoveTo(cx, cy)
			cmd = 'L' | (cmd & 0x20) // further pairs are lines
		case 'l':
			cx, cy = ox+a[0], oy+a[1]
			p.LineTo(cx, cy)
		case 'h':
			cx = ox + a[0]
			p.LineTo(cx, cy)
		case 'v':
			cy = oy + a[0]
			p.LineTo(cx, cy)
		case 'c':
			p.BezierCurveTo(ox+a[0], oy+a[1], ox+a[2], oy+a[3], ox+a[4], oy+a[5])
			lastC = [2]float64{ox + a[2], oy + a[3]}
			cx, cy = ox+a[4], oy+a[5]
		case 's':
			x1, y1 := cx, cy
			if prev == 'c' || prev == 's' {
				x1, y1 = 2*cx-lastC[0], 2*cy-lastC[1]
			}
			p.BezierCurveTo(x1, y1, ox+a[0], oy+a[1], ox+a[2], oy+a[3])
			lastC = [2]float64{ox + a[0], oy + a[1]}
			cx, cy = ox+a[2], oy+a[3]
		case 'q':
			lastQ = [2]float64{ox + a[0], oy + a[1]}
			p.QuadraticCurveTo(lastQ[0], lastQ[1], ox+a[2], oy+a[3])
			cx, cy = ox+a[2], oy+a[3]
		case 't':
			q := [2]float64{cx, cy}
			if prev == 'q' || prev == 't' {
				q = [2]float64{2*cx - lastQ[0], 2*cy - lastQ[1]}
			}
			lastQ = q
			p.QuadraticCurveTo(q[0], q[1], ox+a[0], oy+a[1])
			cx, cy = ox+a[0], oy+a[1]
		case 'a':
			x, y := ox+a[5], oy+a[6]
			p.svgArc(cx, cy, a[0], a[1], a[2]*math.Pi/180, a[3] != 0, a[4] != 0, x, y)
			cx, cy = x, y
		case 'z':
			p.Close()
			cx, cy = sx, sy
		}
		prev = lower
	}
}

// svgArc adds an SVG elliptical arc, converting its end points to a centre
// (SVG 2 appendix B.2).
func (p *Path) svgArc(x0, y0, rx, ry, phi float64, large, sweep bool, x, y float64) {
	rx, ry = math.Abs(rx), math.Abs(ry)
	if x0 == x && y0 == y {
		return
	}
	if rx == 0 || ry == 0 {
		p.LineTo(x, y)
		return
	}
	s, c := math.Sincos(phi)
	dx, dy := (x0-x)/2, (y0-y)/2
	x1, y1 := c*dx+s*dy, -s*dx+c*dy
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	num := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	den := rx*rx*y1*y1 + ry*ry*x1*x1
	k := 0.0
	if num > 0 && den > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*y1/ry, -k*ry*x1/rx
	cx, cy := c*cx1-s*cy1+(x0+x)/2, s*cx1+c*cy1+(y0+y)/2
	a0 := math.Atan2((y1-cy1)/ry, (x1-cx1)/rx)
	a1 := math.Atan2((-y1-cy1)/ry, (-x1-cx1)/rx)
	p.Ellipse(cx, cy, rx, ry, phi, a0, a1, !sweep)
}

func isCommand(c byte) bool {
	switch c | 0x20 {
	case 'm', 'l', 'h', 'v', 'c', 's', 'q', 't', 'a', 'z':
		return true
	}
	return false
}

type pathScanner struct {
	s string
	i int
}

func (s *pathScanner) space() {
	for s.i < len(s.s) {
		switch s.s[s.i] {
		case ' ', '\t', '\n', '\r', '\f', ',':
			s.i++
		default:
			return
		}
	}
}

func (s *pathScanner) flag() (float64, bool) {
	s.space()
	if s.i < len(s.s) && (s.s[s.i] == '0' || s.s[s.i] == '1') {
		s.i++
		return float64(s.s[s.i-1] - '0'), true
	}
	return 0, false
}

func (s *pathScanner) number() (float64, bool) {
	s.space()
	start := s.i
	digits := func() bool {
		n := s.i
		for s.i < len(s.s) && s.s[s.i] >= '0' && s.s[s.i] <= '9' {
			s.i++
		}
		return s.i > n
	}
	sign := func() {
		if s.i < len(s.s) && (s.s[s.i] == '+' || s.s[s.i] == '-') {
			s.i++
		}
	}
	sign()
	ok := digits()
	if s.i < len(s.s) && s.s[s.i] == '.' {
		s.i++
		ok = digits() || ok
	}
	if !ok {
		return 0, false
	}
	if s.i < len(s.s) && s.s[s.i]|0x20 == 'e' {
		mark := s.i
		s.i++
		sign()
		if !digits() {
			s.i = mark
		}
	}
	v, err := strconv.ParseFloat(s.s[start:s.i], 64)
	return v, err == nil && finite(v)
}
