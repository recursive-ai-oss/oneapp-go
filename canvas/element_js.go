//go:build js && wasm

package canvas

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"syscall/js"

	"recursiveai.org/go/oneui/changeset"
)

// Element returns a context that draws on a canvas element of the page. Each
// call returns a new one; keep it, or use Of for a component's own element.
// Settings among the options (WithSettings, Opaque) go to getContext, which
// takes them from the first call for an element only.
func Element(el js.Value, opts ...Option) (*Context, error) {
	if el.Type() != js.TypeObject || el.Get("getContext").Type() != js.TypeFunction {
		return nil, ErrNotCanvas
	}
	want := settingsOf(opts)
	g := el.Call("getContext", "2d", map[string]any{"alpha": !want.Opaque, "colorSpace": want.ColorSpace.String(),
		"willReadFrequently": want.WillReadFrequently, "desynchronized": want.Desynchronized})
	if !g.Truthy() {
		return nil, fmt.Errorf("%w: it has no 2D context", ErrNotCanvas)
	}
	c := newDeviceContext(&element{el: el, g: g})
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

func settingsOf(opts []Option) Settings {
	var c Context
	for _, o := range opts {
		o(&c)
	}
	return c.Settings()
}

// elementHost is a component host whose canvases are elements of the page. slot
// is where the element's context is kept.
type elementHost interface {
	CanvasElement(changeset.NodeID) (el js.Value, slot *any)
}

func elementOf(host any, id changeset.NodeID, opts []Option) (*Context, error) {
	h, ok := host.(elementHost)
	if !ok {
		return nil, fmt.Errorf("%w: the component's host has no canvases", ErrNotCanvas)
	}
	el, slot := h.CanvasElement(id)
	if slot == nil {
		return nil, ErrNotCanvas
	}
	if c, ok := (*slot).(*Context); ok {
		return c, nil
	}
	c, err := Element(el, opts...)
	if err != nil {
		return nil, err
	}
	*slot = c
	return c, nil
}

type element struct {
	el, g js.Value
	// pictures holds the canvases made of patterns' pixels.
	pictures map[*image.RGBA]js.Value
}

const maxPictures = 32

func cssColor(r, g, b uint8, a float64) string {
	return fmt.Sprintf("rgba(%d,%d,%d,%s)", r, g, b, strconv.FormatFloat(a, 'f', 4, 64))
}

func (e *element) transform(m Matrix) {
	e.g.Call("setTransform", m[0], m[1], m[2], m[3], m[4], m[5])
}

// trace makes the browser's current path from p mapped by to.
func (e *element) trace(p *Path, to Matrix) {
	e.g.Call("beginPath")
	for _, s := range p.segs {
		switch s.verb {
		case verbMove:
			x, y := to.Apply(s.p[0], s.p[1])
			e.g.Call("moveTo", x, y)
		case verbLine:
			x, y := to.Apply(s.p[0], s.p[1])
			e.g.Call("lineTo", x, y)
		case verbCubic:
			x1, y1 := to.Apply(s.p[0], s.p[1])
			x2, y2 := to.Apply(s.p[2], s.p[3])
			x, y := to.Apply(s.p[4], s.p[5])
			e.g.Call("bezierCurveTo", x1, y1, x2, y2, x, y)
		case verbClose:
			e.g.Call("closePath")
		}
	}
}

// begin saves the browser's context and gives it the clip and the compositing
// state; the caller restores it.
func (e *element) begin(s *state) {
	e.g.Call("save")
	e.transform(Identity())
	for i := range s.clips {
		e.trace(&s.clips[i].path, Identity())
		e.g.Call("clip", s.clips[i].rule.String())
	}
	e.g.Set("globalAlpha", s.alpha)
	e.g.Set("globalCompositeOperation", compositeNames[s.op])
	e.g.Set("filter", s.filter)
	e.g.Set("imageSmoothingEnabled", s.smooth)
	e.g.Set("imageSmoothingQuality", s.quality.String())
	e.g.Set("shadowColor", cssColor(s.shadow.R, s.shadow.G, s.shadow.B, float64(s.shadow.A)/255))
	e.g.Set("shadowBlur", s.shadowBlur)
	e.g.Set("shadowOffsetX", s.shadowX)
	e.g.Set("shadowOffsetY", s.shadowY)
}

func (e *element) end() { e.g.Call("restore") }

func (e *element) pen(s *state) {
	e.g.Set("lineWidth", s.lineWidth)
	e.g.Set("lineCap", capNames[s.cap])
	e.g.Set("lineJoin", joinNames[s.join])
	e.g.Set("miterLimit", s.miter)
	dash := make([]any, len(s.dash))
	for i, v := range s.dash {
		dash[i] = v
	}
	e.g.Call("setLineDash", dash)
	e.g.Set("lineDashOffset", s.dashOffset)
}

// canvasOf makes a canvas that holds a premultiplied picture.
func canvasOf(src *image.RGBA) js.Value {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	straight := make([]byte, w*h*4)
	for i := 0; i < len(straight); i += 4 {
		if a := int(src.Pix[i+3]); a > 0 {
			for k := range 3 {
				straight[i+k] = uint8(min(255, (int(src.Pix[i+k])*255+a/2)/a))
			}
			straight[i+3] = uint8(a)
		}
	}
	el := js.Global().Get("document").Call("createElement", "canvas")
	el.Set("width", w)
	el.Set("height", h)
	g := el.Call("getContext", "2d")
	data := g.Call("createImageData", w, h)
	js.CopyBytesToJS(data.Get("data"), straight)
	g.Call("putImageData", data, 0, 0)
	return el
}

// style is the browser's fill or stroke style for a paint. Gradients are made
// for each draw, so stops added since the last one are in them.
func (e *element) style(p Paint) any {
	const none = "rgba(0,0,0,0)"
	switch p := p.(type) {
	case solid:
		return cssColor(p.R, p.G, p.B, float64(p.A)/255)
	case *Gradient:
		q := p.p
		if !finite(q[:]...) || p.kind == radial && (q[2] < 0 || q[5] < 0) {
			return none
		}
		var g js.Value
		switch p.kind {
		case linear:
			g = e.g.Call("createLinearGradient", q[0], q[1], q[2], q[3])
		case radial:
			g = e.g.Call("createRadialGradient", q[0], q[1], q[2], q[3], q[4], q[5])
		default:
			g = e.g.Call("createConicGradient", q[2], q[0], q[1])
		}
		for _, s := range p.stops {
			c := s.c // premultiplied
			if c[3] > 0 {
				for i := range 3 {
					c[i] = min(c[i]/c[3], 1)
				}
			}
			v := func(f float32) uint8 { return uint8(math.Round(float64(f) * 255)) }
			g.Call("addColorStop", s.at, cssColor(v(c[0]), v(c[1]), v(c[2]), float64(c[3])))
		}
		return g
	case *Pattern:
		pic, ok := e.pictures[p.src]
		if !ok {
			if e.pictures == nil || len(e.pictures) >= maxPictures {
				e.pictures = map[*image.RGBA]js.Value{}
			}
			pic = canvasOf(p.src)
			e.pictures[p.src] = pic
		}
		g := e.g.Call("createPattern", pic, repeatNames[min(int(p.rep), len(repeatNames)-1)])
		if !p.ok || !g.Truthy() {
			return none
		}
		if m, ok := p.inv.Invert(); ok {
			g.Call("setTransform", map[string]any{"a": m[0], "b": m[1], "c": m[2], "d": m[3], "e": m[4], "f": m[5]})
		}
		return g
	}
	return none
}

func (e *element) fill(s *state, p *Path, rule FillRule, paint Paint) {
	e.begin(s)
	defer e.end()
	if pic, ok := paint.(*picture); ok {
		e.transform(s.m)
		e.g.Call("drawImage", canvasOf(pic.src), pic.x, pic.y, float64(pic.src.Rect.Dx())/pic.sx, float64(pic.src.Rect.Dy())/pic.sy)
		return
	}
	e.trace(p, Identity())
	e.transform(s.m)
	e.g.Set("fillStyle", e.style(paint))
	e.g.Call("fill", rule.String())
}

func (e *element) stroke(s *state, p *Path, to Matrix, paint Paint) {
	e.begin(s)
	defer e.end()
	e.transform(s.m)
	e.trace(p, to)
	e.pen(s)
	e.g.Set("strokeStyle", e.style(paint))
	e.g.Call("stroke")
}

func (e *element) erase(s *state, p *Path) {
	e.begin(s)
	defer e.end()
	e.trace(p, Identity())
	e.g.Call("clip")
	w, h := e.size()
	e.g.Call("clearRect", 0, 0, w, h)
}

func (e *element) setText(t TextStyle) {
	or := func(v, def string) string {
		if v == "" {
			return def
		}
		return v
	}
	e.g.Set("font", t.Font)
	e.g.Set("textAlign", alignNames[t.Align])
	e.g.Set("textBaseline", baselineNames[t.Baseline])
	e.g.Set("direction", t.Direction.String())
	e.g.Set("letterSpacing", px(t.LetterSpacing))
	e.g.Set("wordSpacing", px(t.WordSpacing))
	e.g.Set("fontKerning", or(t.Kerning, "auto"))
	e.g.Set("textRendering", or(t.Rendering, "auto"))
	e.g.Set("fontStretch", or(t.Stretch, "normal"))
	e.g.Set("fontVariantCaps", or(t.VariantCaps, "normal"))
	e.g.Set("lang", or(t.Lang, "inherit"))
}

func (e *element) text(s *state, text string, x, y float64, maxWidth []float64, stroke bool) {
	e.begin(s)
	defer e.end()
	e.transform(s.m)
	e.setText(s.text)
	args := []any{text, x, y}
	if len(maxWidth) > 0 {
		args = append(args, maxWidth[0])
	}
	if stroke {
		e.pen(s)
		e.g.Set("strokeStyle", e.style(s.stroke))
		e.g.Call("strokeText", args...)
		return
	}
	e.g.Set("fillStyle", e.style(s.fill))
	e.g.Call("fillText", args...)
}

func (e *element) measure(s *state, text string) TextMetrics {
	e.g.Call("save")
	defer e.end()
	e.setText(s.text)
	m := e.g.Call("measureText", text)
	get := func(name string) float64 {
		if v := m.Get(name); v.Type() == js.TypeNumber {
			return v.Float()
		}
		return 0
	}
	return TextMetrics{
		Width: get("width"), ActualBoundingBoxLeft: get("actualBoundingBoxLeft"), ActualBoundingBoxRight: get("actualBoundingBoxRight"),
		ActualBoundingBoxAscent: get("actualBoundingBoxAscent"), ActualBoundingBoxDescent: get("actualBoundingBoxDescent"),
		FontBoundingBoxAscent: get("fontBoundingBoxAscent"), FontBoundingBoxDescent: get("fontBoundingBoxDescent"),
		EmHeightAscent: get("emHeightAscent"), EmHeightDescent: get("emHeightDescent"),
		HangingBaseline: get("hangingBaseline"), AlphabeticBaseline: get("alphabeticBaseline"), IdeographicBaseline: get("ideographicBaseline"),
	}
}

// validFont asks the browser: it keeps the old font when given text that is
// not one.
func (e *element) validFont(font string) bool {
	e.g.Call("save")
	defer e.end()
	e.g.Set("font", "7.375px monospace")
	marker := e.g.Get("font").String()
	e.g.Set("font", font)
	return e.g.Get("font").String() != marker || strings.Contains(font, "7.375")
}

// validColor asks the browser, which keeps the old style when given text that
// is not a colour.
func (e *element) validColor(v string) bool {
	e.g.Call("save")
	defer e.end()
	e.g.Set("fillStyle", "#010203")
	e.g.Set("fillStyle", v)
	return e.g.Get("fillStyle").String() != "#010203" || strings.EqualFold(v, "#010203")
}

func (e *element) pixels(dst *image.NRGBA) {
	r := dst.Rect
	data := e.g.Call("getImageData", r.Min.X, r.Min.Y, r.Dx(), r.Dy())
	js.CopyBytesToGo(dst.Pix, data.Get("data"))
}

func (e *element) put(src *image.NRGBA, at image.Point) {
	data := e.g.Call("createImageData", src.Rect.Dx(), src.Rect.Dy())
	js.CopyBytesToJS(data.Get("data"), src.Pix)
	e.g.Call("putImageData", data, at.X, at.Y)
}

func (e *element) dataURL(mediaType string, quality float64) string {
	if quality >= 0 && quality <= 1 {
		return e.el.Call("toDataURL", mediaType, quality).String()
	}
	return e.el.Call("toDataURL", mediaType).String()
}

func (e *element) size() (int, int) { return e.el.Get("width").Int(), e.el.Get("height").Int() }

func (e *element) resize(w, h int) {
	e.el.Set("width", w)
	e.el.Set("height", h)
}
