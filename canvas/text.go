package canvas

import (
	"errors"
	"fmt"
	"html"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"recursiveai.org/go/oneapp/internal/sysfont"
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// TextAlign says which part of the text sits at the x given.
type TextAlign uint8

// The alignments; AlignStart, the initial one, follows the direction.
const (
	AlignStart TextAlign = iota
	AlignEnd
	AlignLeft
	AlignRight
	AlignCenter
)

// TextBaseline says which line of the text sits at the y given.
type TextBaseline uint8

// The baselines; BaselineAlphabetic is the initial one.
const (
	BaselineAlphabetic TextBaseline = iota
	BaselineTop
	BaselineHanging
	BaselineMiddle
	BaselineIdeographic
	BaselineBottom
)

// Direction is the base direction of text (Unicode Annex 9).
type Direction uint8

// The directions.
const (
	DirectionInherit Direction = iota // the initial one: that of the page, left to right here
	LeftToRight
	RightToLeft
)

// TextStyle is everything about how text is set.
type TextStyle struct {
	Font          string // the CSS font shorthand, "10px sans-serif" at first
	Align         TextAlign
	Baseline      TextBaseline
	Direction     Direction
	LetterSpacing float64 // extra pixels after each letter
	WordSpacing   float64 // extra pixels after each space
	Kerning       string  // font-kerning: "auto", "normal" or "none"
	Rendering     string  // text-rendering: "auto", "optimizeSpeed", ...
	Stretch       string  // font-stretch: "condensed", "normal", ...
	VariantCaps   string  // font-variant-caps: "small-caps", ...
	Lang          string  // language tag, for forms particular to a language
}

func defaultText() TextStyle {
	return TextStyle{Font: "10px sans-serif", Kerning: "auto", Rendering: "auto", Stretch: "normal", VariantCaps: "normal"}
}

// ErrFont reports text that is not a CSS font shorthand.
var ErrFont = errors.New("canvas: not a CSS font")

const (
	maxFontText = 512
	// maxText bounds the runes of one string; the rest is left off.
	maxText = 8192
)

// TextStyle returns how text is set now.
func (c *Context) TextStyle() TextStyle { return c.text }

// SetFont sets the font as the CSS font shorthand writes it, for example
// "italic bold 16px serif". Lengths relative to the font are relative to 10px.
// Text that is not a font leaves it as it was.
func (c *Context) SetFont(font string) error {
	c.before()
	font = strings.TrimSpace(font)
	switch strings.ToLower(font) {
	case "", "inherit", "initial", "unset", "revert", "revert-layer":
		return fmt.Errorf("%w: %.40q", ErrFont, font)
	}
	if len(font) > maxFontText || strings.ContainsAny(font, ";{}<>!\\") || strings.Contains(font, "/*") || !balanced(font) || strings.Count(font, `"`)%2 != 0 {
		return fmt.Errorf("%w: %.40q", ErrFont, font)
	}
	var ok bool
	if c.dev != nil {
		ok = c.dev.validFont(font)
	} else {
		ok = c.set.validFont(c, font)
	}
	if !ok {
		return fmt.Errorf("%w: %.40q", ErrFont, font)
	}
	c.text.Font = font
	return nil
}

func (engineText) validFont(c *Context, font string) bool {
	// A value the engine rejects leaves the marker size in force.
	const marker = 7.375
	size, ok := c.fontSize(font)
	return ok && (size != marker || strings.Contains(font, "7.375"))
}

func (c *Context) fontSize(font string) (float64, bool) {
	page, _, ok := c.layout(`<span id="t" style="font:7.375px monospace;font:`+html.EscapeString(font)+`">x</span>`, "")
	if !ok {
		return 0, false
	}
	l := onerender.NewDisplayList()
	if page.Paint(l, onerender.PaintOptions{}) != nil {
		return 0, false
	}
	for i, it := range l.All() {
		if it.Kind == onerender.ItemGlyphRun {
			if r := l.RunOf(i); r != nil {
				return r.Size, true
			}
		}
	}
	return 0, true // a size of zero draws nothing
}

// SetTextAlign sets the horizontal anchor.
func (c *Context) SetTextAlign(a TextAlign) {
	c.before()
	if a <= AlignCenter {
		c.text.Align = a
	}
}

// SetTextBaseline sets the vertical anchor.
func (c *Context) SetTextBaseline(b TextBaseline) {
	c.before()
	if b <= BaselineBottom {
		c.text.Baseline = b
	}
}

// SetDirection sets the base direction of text.
func (c *Context) SetDirection(d Direction) {
	c.before()
	if d <= RightToLeft {
		c.text.Direction = d
	}
}

func spacing(v float64) bool { return finite(v) && math.Abs(v) <= 1e4 }

// SetLetterSpacing adds space after each letter, in pixels.
func (c *Context) SetLetterSpacing(px float64) {
	c.before()
	if spacing(px) {
		c.text.LetterSpacing = px
	}
}

// SetWordSpacing adds space between words, in pixels.
func (c *Context) SetWordSpacing(px float64) {
	c.before()
	if spacing(px) {
		c.text.WordSpacing = px
	}
}

func oneOf(v string, set ...string) bool {
	for _, s := range set {
		if v == s {
			return true
		}
	}
	return false
}

// SetFontKerning sets font-kerning: "auto", "normal" or "none".
func (c *Context) SetFontKerning(v string) {
	c.before()
	if oneOf(v, "auto", "normal", "none") {
		c.text.Kerning = v
	}
}

// SetTextRendering sets text-rendering: "auto", "optimizeSpeed",
// "optimizeLegibility" or "geometricPrecision".
func (c *Context) SetTextRendering(v string) {
	c.before()
	if oneOf(v, "auto", "optimizeSpeed", "optimizeLegibility", "geometricPrecision") {
		c.text.Rendering = v
	}
}

// SetFontStretch sets the width of the face, a CSS font-stretch keyword.
func (c *Context) SetFontStretch(v string) {
	c.before()
	if oneOf(v, "ultra-condensed", "extra-condensed", "condensed", "semi-condensed", "normal", "semi-expanded", "expanded", "extra-expanded", "ultra-expanded") {
		c.text.Stretch = v
	}
}

// SetFontVariantCaps sets the small or titling capitals, a CSS
// font-variant-caps keyword.
func (c *Context) SetFontVariantCaps(v string) {
	c.before()
	if oneOf(v, "normal", "small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps") {
		c.text.VariantCaps = v
	}
}

// SetLang sets the language of the text, a BCP 47 tag.
func (c *Context) SetLang(lang string) {
	c.before()
	if len(lang) <= 64 {
		c.text.Lang = lang
	}
}

// TextMetrics is what MeasureText answers, in pixels, as the TextMetrics of the
// HTML Standard. Horizontal distances are from the point the text is aligned
// on and vertical ones from the line the baseline setting names.
type TextMetrics struct {
	Width                    float64 // the advance
	ActualBoundingBoxLeft    float64 // ink, positive leftwards
	ActualBoundingBoxRight   float64
	ActualBoundingBoxAscent  float64 // ink, positive upwards
	ActualBoundingBoxDescent float64
	FontBoundingBoxAscent    float64 // the font's line
	FontBoundingBoxDescent   float64
	EmHeightAscent           float64
	EmHeightDescent          float64
	HangingBaseline          float64
	AlphabeticBaseline       float64
	IdeographicBaseline      float64
}

type glyphRun struct {
	face  *onerender.FontFace
	size  float64
	slant float64
	ids   []uint16
	x, y  []float64 // pens, from the left end of the baseline
}

type shapedText struct {
	runs            []glyphRun
	width           float64
	size            float64 // of the first run
	ascent, descent float64 // of the first available font's line
}

type shapeKey struct {
	text  string
	style TextStyle
}

// maxShaped bounds the shaped strings a context remembers.
const maxShaped = 256

var installed = sync.OnceValue(func() *sysfont.Provider { return sysfont.New() })

// defaultFonts are those of a window: the font packages the program imports,
// then the fonts installed on the system.
func defaultFonts() *onerender.Fonts {
	f := onerender.NewRegisteredFonts()
	sys := installed()
	f.SetSystemFonts(sys)
	return f
}

// linePage is a page holding one run of text set one way.
type linePage struct {
	setting    [2]string
	page       *onerender.Page
	span, text onerender.NodeID
}

// typesetter sets text for a context that rasterizes itself. It is reached
// only through this interface, which New fills, so that a program which draws
// only on a browser's canvases does not link the page engine.
type typesetter interface {
	validFont(c *Context, font string) bool
	measure(c *Context, text string) TextMetrics
	draw(c *Context, text string, x, y float64, maxWidth []float64, stroke bool)
	color(s string) (color.NRGBA, error)
}

type engineText struct{}

func (engineText) color(s string) (color.NRGBA, error) { return ParseColor(s) }

// layout lays markup out on a page of its own with the context's fonts.
func (c *Context) layout(body, lang string) (*onerender.Page, *onehtml.Document, bool) {
	src := `<!DOCTYPE html><html lang="` + html.EscapeString(lang) + `"><head><meta charset="utf-8"></head><body style="margin:0"><div style="position:absolute;left:0;top:0;white-space:pre;font:10px sans-serif;color:#000">` + body + `</div>`
	doc, err := onehtml.ParseBytes([]byte(src))
	if err != nil {
		return nil, nil, false
	}
	if c.fonts == nil {
		c.fonts = defaultFonts()
	}
	page := onerender.NewPage(onerender.Options{Width: 1 << 16, Height: 1 << 12, Fonts: c.fonts})
	if page.LoadDocument(doc) != nil {
		return nil, nil, false
	}
	return page, doc, true
}

// shape sets a string: font fallback, shaping and reordering are the page
// engine's, so canvas text is the text the page would show.
func (c *Context) shape(text string) *shapedText {
	// ASCII whitespace becomes a space (HTML Standard, the text preparation
	// algorithm).
	var b strings.Builder
	n := 0
	for _, r := range text {
		if n++; n > maxText {
			break
		}
		switch r {
		case '\t', '\n', '\f', '\r':
			r = ' '
		case 0:
			r = utf8.RuneError
		}
		b.WriteRune(r)
	}
	st := c.text
	st.Align, st.Baseline = 0, 0
	key := shapeKey{b.String(), st}
	if s, ok := c.shaped[key]; ok {
		return s
	}
	css := "font:" + st.Font + ";letter-spacing:" + px(st.LetterSpacing) + ";word-spacing:" + px(st.WordSpacing)
	for _, p := range [...][2]string{{"font-kerning", st.Kerning}, {"text-rendering", st.Rendering}, {"font-stretch", st.Stretch}, {"font-variant-caps", st.VariantCaps}} {
		if p[1] != "" {
			css += ";" + p[0] + ":" + p[1]
		}
	}
	dir := "ltr"
	if st.Direction == RightToLeft {
		dir = "rtl"
	}
	// An empty string still has the font's line; the probe measures it.
	shown := key.text
	if shown == "" {
		shown = "\u200b"
	}
	attrs := `<span id="t" dir="` + dir + `" style="` + html.EscapeString(css) + `">`
	out := &shapedText{}
	// Strings set the same way share a page, which only changes its text:
	// making one costs far more than laying a line out again.
	setting := [2]string{attrs, st.Lang}
	p := c.line
	if p == nil || p.setting != setting {
		page, doc, ok := c.layout(attrs+"x</span>", st.Lang)
		if !ok {
			return out
		}
		span := doc.ElementByID("t")
		p = &linePage{setting: setting, page: page, span: page.NodeOf(span), text: page.NodeOf(span.FirstChild())}
		c.line = p
	}
	page := p.page
	page.Tree().SetText(p.text, shown)
	l := onerender.NewDisplayList()
	if page.Paint(l, onerender.PaintOptions{}) != nil {
		return out
	}
	box, ok := page.BoundingClientRect(p.span)
	if !ok {
		return out
	}
	baseline := math.NaN()
	for i, it := range l.All() {
		if it.Kind != onerender.ItemGlyphRun {
			continue
		}
		r := l.RunOf(i)
		if r == nil || r.Face == nil || r.Face.Face == nil || r.Shadow {
			continue
		}
		ids, xs, ys, _ := l.GlyphsOf(i)
		if math.IsNaN(baseline) {
			baseline, out.size = r.Origin[1], r.Size
		}
		g := glyphRun{face: r.Face, size: r.Size, slant: r.SynthSlant, ids: append([]uint16(nil), ids...), x: make([]float64, len(ids)), y: make([]float64, len(ids))}
		for k := range ids {
			g.x[k] = r.Origin[0] + xs[k] - box.X
			g.y[k] = r.Origin[1] - baseline
			if ys != nil {
				g.y[k] += ys[k]
			}
		}
		out.runs = append(out.runs, g)
	}
	if math.IsNaN(baseline) {
		baseline = box.Y + 0.8*box.H
	}
	out.width, out.ascent, out.descent = box.W, baseline-box.Y, box.Y+box.H-baseline
	if key.text == "" {
		out.width, out.runs = 0, nil
	}
	if c.shaped == nil || len(c.shaped) >= maxShaped {
		c.shaped = map[shapeKey]*shapedText{}
	}
	c.shaped[key] = out
	return out
}

func px(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "px" }

// anchor is where the pen starts and where the baseline lies, from the point a
// text call names.
func (c *Context) anchor(s *shapedText) (dx, dy, emAsc, emDesc float64) {
	if h := s.ascent + s.descent; h > 0 {
		emAsc, emDesc = s.size*s.ascent/h, s.size*s.descent/h
	}
	switch c.text.Align {
	case AlignCenter:
		dx = -s.width / 2
	case AlignRight:
		dx = -s.width
	case AlignStart:
		if c.text.Direction == RightToLeft {
			dx = -s.width
		}
	case AlignEnd:
		if c.text.Direction != RightToLeft {
			dx = -s.width
		}
	}
	switch c.text.Baseline {
	case BaselineTop:
		dy = emAsc
	case BaselineHanging:
		dy = 0.8 * s.ascent
	case BaselineMiddle:
		dy = (emAsc - emDesc) / 2
	case BaselineIdeographic:
		dy = -s.descent
	case BaselineBottom:
		dy = -emDesc
	}
	return
}

// MeasureText answers how text would be set, from the same glyphs that FillText
// draws.
func (c *Context) MeasureText(text string) TextMetrics {
	c.before()
	if c.dev != nil {
		return c.dev.measure(&c.state, text)
	}
	return c.set.measure(c, text)
}

func (engineText) measure(c *Context, text string) TextMetrics {
	s := c.shape(text)
	dx, dy, emAsc, emDesc := c.anchor(s)
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, r := range s.runs {
		face := r.face.OutlineFont()
		k := r.size / float64(max(1, face.UnitsPerEm()))
		for i, g := range r.ids {
			var gx0, gy0, gx1, gy1 float64 // from the pen, y down
			if cg, ok := colorGlyph(r.face, g, min(r.size, 64)); ok {
				f := r.size
				gx0, gy0 = cg.LeftEm*f, -cg.TopEm*f
				gx1, gy1 = gx0+cg.WidthEm*f, gy0+cg.HeightEm*f
			} else if b, _, err := face.GlyphBounds(onefont.GlyphID(g)); err == nil && !b.Empty() {
				gx0, gx1 = float64(b.MinX)*k, float64(b.MaxX)*k
				gy0, gy1 = -float64(b.MaxY)*k, -float64(b.MinY)*k
				gx0, gx1 = gx0+min(r.slant*float64(b.MinY)*k, r.slant*float64(b.MaxY)*k), gx1+max(r.slant*float64(b.MinY)*k, r.slant*float64(b.MaxY)*k)
			} else {
				continue
			}
			x0, y0 = min(x0, r.x[i]+gx0), min(y0, r.y[i]+gy0)
			x1, y1 = max(x1, r.x[i]+gx1), max(y1, r.y[i]+gy1)
		}
	}
	m := TextMetrics{
		Width:                 s.width,
		FontBoundingBoxAscent: s.ascent - dy, FontBoundingBoxDescent: s.descent + dy,
		EmHeightAscent: emAsc - dy, EmHeightDescent: emDesc + dy,
		HangingBaseline: 0.8*s.ascent - dy, AlphabeticBaseline: -dy, IdeographicBaseline: -s.descent - dy,
	}
	if x0 <= x1 {
		m.ActualBoundingBoxLeft, m.ActualBoundingBoxRight = -(x0 + dx), x1+dx
		m.ActualBoundingBoxAscent, m.ActualBoundingBoxDescent = -(y0 + dy), y1+dy
	}
	return m
}

func colorGlyph(face *onerender.FontFace, g uint16, ppem float64) (*raster.ColorGlyph, bool) {
	return raster.RasterizeColorGlyph(face, g, ppem, onerender.Color{A: 1}, 0)
}

// FillText draws text at (x, y) with the fill style. With maxWidth, text wider
// than that is narrowed to fit. Colour glyphs, such as emoji, keep their
// colours.
func (c *Context) FillText(text string, x, y float64, maxWidth ...float64) {
	c.drawText(text, x, y, maxWidth, false)
}

// StrokeText outlines text with the stroke style.
func (c *Context) StrokeText(text string, x, y float64, maxWidth ...float64) {
	c.drawText(text, x, y, maxWidth, true)
}

func (c *Context) drawText(text string, x, y float64, maxWidth []float64, stroke bool) {
	c.before()
	if !finite(x, y) || c.img.Rect.Empty() {
		return
	}
	if c.dev != nil {
		if len(maxWidth) == 0 || maxWidth[0] > 0 && finite(maxWidth[0]) {
			c.dev.text(&c.state, text, x, y, maxWidth, stroke)
			c.dirty()
		}
		return
	}
	c.set.draw(c, text, x, y, maxWidth, stroke)
}

func (engineText) draw(c *Context, text string, x, y float64, maxWidth []float64, stroke bool) {
	s := c.shape(text)
	squeeze := 1.0
	if len(maxWidth) > 0 {
		w := maxWidth[0]
		if !(w > 0) {
			return
		}
		if s.width > w {
			squeeze = w / s.width
		}
	}
	dx, dy, _, _ := c.anchor(s)
	ctm := c.m
	m := ctm.Multiply(Matrix{squeeze, 0, 0, 1, x, y}).Multiply(Matrix{1, 0, 0, 1, dx, dy})
	outline := &Path{}
	type picture struct {
		cg         *raster.ColorGlyph
		x, y, size float64
	}
	var pictures []picture
	var glyph onefont.Path
	for _, r := range s.runs {
		face := r.face.OutlineFont()
		k := r.size / float64(max(1, face.UnitsPerEm()))
		for i, g := range r.ids {
			if !stroke {
				// The glyph's picture is made at the size it will show at.
				ppem := min(r.size*math.Sqrt(math.Abs(m[0]*m[3]-m[1]*m[2])), raster.MaxColorGlyphPixelsPerEm)
				fg := onerender.Color{A: 1}
				if col, ok := c.fill.(solid); ok {
					fg = onerender.ColorFrom(colorNRGBA(col))
				}
				if cg, ok := raster.RasterizeColorGlyph(r.face, g, math.Ceil(ppem), fg, 0); ok {
					pictures = append(pictures, picture{cg, r.x[i], r.y[i], r.size})
					continue
				}
			}
			glyph.Reset()
			if face.Outline(onefont.GlyphID(g), &glyph) != nil {
				continue
			}
			px, py, slant := r.x[i], r.y[i], r.slant
			at := func(p onefont.Point) (float64, float64) {
				return px + (float64(p.X)+slant*float64(p.Y))*k, py - float64(p.Y)*k
			}
			for _, seg := range glyph.Segments {
				x0, y0 := at(seg.Pts[0])
				switch seg.Kind {
				case onefont.PathMove:
					outline.moveTo(m, x0, y0)
				case onefont.PathLine:
					outline.lineTo(m, x0, y0)
				case onefont.PathQuad:
					x1, y1 := at(seg.Pts[1])
					outline.quadTo(m, x0, y0, x1, y1)
				case onefont.PathCubic:
					x1, y1 := at(seg.Pts[1])
					x2, y2 := at(seg.Pts[2])
					outline.cubicTo(m, x0, y0, x1, y1, x2, y2)
				case onefont.PathClose:
					outline.Close()
				}
			}
		}
	}
	if !outline.Empty() {
		if !stroke {
			c.fillDevice(outline, NonZero, c.fill)
		} else if inv, ok := ctm.Invert(); ok {
			c.strokeUser(outline, inv, c.stroke)
		}
	}
	for _, p := range pictures {
		src := p.cg.Image
		c.m = m
		// An unusable picture leaves its glyph out.
		_ = c.DrawImageRect(src, src.Bounds(), p.x+p.cg.LeftEm*p.size, p.y-p.cg.TopEm*p.size, p.cg.WidthEm*p.size, p.cg.HeightEm*p.size)
		c.m = ctm
	}
}

// balanced reports whether parentheses and quotes in s close.
func balanced(s string) bool {
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0 && strings.Count(s, "'")%2 == 0
}
