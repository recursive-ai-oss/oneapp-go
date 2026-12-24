package canvas

import (
	"image/color"
	"slices"
)

// ColorSpace is the color space of a canvas's bitmap.
type ColorSpace uint8

// The color spaces. A context that rasterizes itself, as in a window, keeps
// its bitmap in sRGB whatever was asked for; a browser honours DisplayP3 where
// it can.
const (
	SRGB ColorSpace = iota
	DisplayP3
)

// Settings are what getContext("2d", settings) takes (HTML Standard section
// 4.12.5.1). The zero value is the default.
type Settings struct {
	Opaque             bool // no alpha channel: the bitmap starts opaque black after every reset
	ColorSpace         ColorSpace
	WillReadFrequently bool // a hint
	Desynchronized     bool // a hint
}

// WithSettings sets the settings of a new context.
func WithSettings(s Settings) Option {
	return func(c *Context) {
		c.opaque = s.Opaque
		s.Opaque = false
		if s.ColorSpace > DisplayP3 {
			s.ColorSpace = SRGB
		}
		c.extra = s
	}
}

// Settings returns the settings the context was made with.
func (c *Context) Settings() Settings {
	s := c.extra
	s.Opaque = c.opaque
	return s
}

// SmoothingQuality is how much care a smoothed, scaled picture gets.
type SmoothingQuality uint8

// The qualities; QualityLow is the initial one.
const (
	QualityLow SmoothingQuality = iota
	QualityMedium
	QualityHigh
)

// SetSmoothingQuality sets the quality of picture smoothing. It is a hint: a
// context that rasterizes itself filters the same way at each.
func (c *Context) SetSmoothingQuality(q SmoothingQuality) {
	c.before()
	if q <= QualityHigh {
		c.quality = q
	}
}

// SmoothingQuality returns the quality of picture smoothing.
func (c *Context) SmoothingQuality() SmoothingQuality { return c.quality }

// ImageSmoothing reports whether scaled pictures are smoothed, true at first.
func (c *Context) ImageSmoothing() bool { return c.smooth }

// LineWidth returns the width of strokes.
func (c *Context) LineWidth() float64 { return c.lineWidth }

// LineCap returns how lines end.
func (c *Context) LineCap() LineCap { return c.cap }

// LineJoin returns how lines meet.
func (c *Context) LineJoin() LineJoin { return c.join }

// MiterLimit returns the limit of miter joins.
func (c *Context) MiterLimit() float64 { return c.miter }

// LineDashOffset returns where in the dash pattern lines start.
func (c *Context) LineDashOffset() float64 { return c.dashOffset }

// CompositeOperation returns how drawing combines with the bitmap.
func (c *Context) CompositeOperation() CompositeOp { return c.op }

// ShadowColor returns the color of shadows, transparent black at first.
func (c *Context) ShadowColor() color.NRGBA { return c.shadow }

// ShadowBlur returns the blur of shadows.
func (c *Context) ShadowBlur() float64 { return c.shadowBlur }

// ShadowOffset returns how far shadows fall from their shapes, in pixels.
func (c *Context) ShadowOffset() (x, y float64) { return c.shadowX, c.shadowY }

// FillStyle returns what fills paint with.
func (c *Context) FillStyle() Paint { return c.fill }

// StrokeStyle returns what strokes paint with.
func (c *Context) StrokeStyle() Paint { return c.stroke }

// SolidColor returns the color of a paint made by Solid, and false for a
// gradient or a pattern.
func SolidColor(p Paint) (color.NRGBA, bool) {
	s, ok := p.(solid)
	return color.NRGBA(s), ok
}

// GradientKind is the shape of a gradient.
type GradientKind uint8

// The shapes, one per constructor.
const (
	LinearGradient GradientKind = iota
	RadialGradient
	ConicGradient
)

// ColorStop is a color at an offset of a gradient.
type ColorStop struct {
	// Offset is the place along the gradient, 0 to 1.
	Offset float64
	// Color is the colour there.
	Color color.NRGBA
}

// Kind returns the shape of the gradient.
func (g *Gradient) Kind() GradientKind {
	switch g.kind {
	case radial:
		return RadialGradient
	case conic:
		return ConicGradient
	}
	return LinearGradient
}

// Parameters returns the numbers the gradient was made from, in the order of
// its constructor's arguments.
func (g *Gradient) Parameters() []float64 {
	switch g.kind {
	case radial:
		return slices.Clone(g.p[:6])
	case conic:
		return []float64{g.p[2], g.p[0], g.p[1]}
	}
	return slices.Clone(g.p[:4])
}

// Stops returns the color stops in the order they were added.
func (g *Gradient) Stops() []ColorStop { return slices.Clone(g.added) }
