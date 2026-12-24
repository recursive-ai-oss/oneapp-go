package canvas_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/canvashook"
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/canvas"
	"recursiveai.org/go/oneapp/internal/sysfont"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts" // Latin on any machine
)

var (
	red   = color.NRGBA{255, 0, 0, 255}
	green = color.NRGBA{0, 255, 0, 255}
	blue  = color.NRGBA{0, 0, 255, 255}
)

func count(img *image.NRGBA, c color.NRGBA) (n int) {
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if img.NRGBAAt(x, y) == c {
				n++
			}
		}
	}
	return
}

func Example() {
	c := canvas.New(200, 120)
	c.SetFillColor(color.NRGBA{R: 255, A: 255})
	c.FillRect(10, 10, 50, 100)
	p, err := canvas.ParsePath("M130 10h60v100h-60z")
	if err != nil {
		panic(err)
	}
	c.FillPath(p, canvas.NonZero)
	fmt.Println(c.Image().NRGBAAt(20, 20))
	fmt.Println(c.IsPointInPath(p, 150, 50, canvas.NonZero), c.IsPointInPath(p, 5, 5, canvas.NonZero))
	// Output:
	// {255 0 0 255}
	// true false
}

func ExampleGradient() {
	c := canvas.New(200, 10)
	g := canvas.NewLinearGradient(0, 0, 200, 0)
	c.SetFillStyle(g)
	// Stops added after the gradient became the style still apply.
	g.AddColorStop(0, color.NRGBA{255, 0, 0, 255})
	g.AddColorStop(1, color.NRGBA{0, 0, 255, 255})
	c.FillRect(0, 0, 200, 10)
	fmt.Println(c.Image().NRGBAAt(2, 5), c.Image().NRGBAAt(197, 5))
	// Output: {252 0 3 255} {3 0 252 255}
}

func ExampleContext_MeasureText() {
	c := canvas.New(300, 50)
	if err := c.SetFont("32px sans-serif"); err != nil {
		panic(err)
	}
	m := c.MeasureText("Hello")
	c.FillText("Hello", 0, 36)
	fmt.Println(m.Width > 40, m.ActualBoundingBoxRight <= m.Width+1)
	// Output: true true
}

func TestShapesAndState(t *testing.T) {
	c := canvas.New(200, 120)
	c.SetFillColor(red)
	c.FillRect(10, 10, 50, 100)
	c.Save()
	c.SetFillColor(green)
	c.Translate(70, 10)
	c.FillRect(0, 0, 50, 100)
	c.Restore()
	c.SetFillColor(blue)
	c.BeginPath()
	c.Rect(130, 10, 60, 100)
	c.Fill(canvas.NonZero)
	img := c.Image()
	for _, v := range []struct {
		c    color.NRGBA
		want int
	}{{red, 5000}, {green, 5000}, {blue, 6000}} {
		if got := count(img, v.c); got != v.want {
			t.Errorf("%v: %d pixels, want %d", v.c, got, v.want)
		}
	}
	c.ClearRect(10, 10, 50, 100)
	if count(c.Image(), red) != 0 {
		t.Error("clearRect left red")
	}
	c.Resize(100, 120)
	if count(c.Image(), green) != 0 || c.Width() != 100 || c.CurrentTransform() != canvas.Identity() {
		t.Error("resize did not clear and reset")
	}
}

func TestStrokeFollowsTransform(t *testing.T) {
	c := canvas.New(100, 100)
	c.Scale(4, 1)
	c.SetStrokeColor(red)
	c.SetLineWidth(10)
	c.BeginPath()
	c.MoveTo(10, 10)
	c.LineTo(10, 90)
	c.Stroke()
	// A vertical line under a horizontal scale of 4 is 40 pixels wide.
	if got := count(c.Image(), red); got != 40*80 {
		t.Errorf("stroke covers %d pixels, want %d", got, 40*80)
	}
	if !c.IsPointInStroke(nil, 25, 50) || c.IsPointInStroke(nil, 65, 50) {
		t.Error("isPointInStroke")
	}
}

func TestComposite(t *testing.T) {
	at := func(op canvas.CompositeOp, x int) color.NRGBA {
		c := canvas.New(30, 10)
		c.SetFillColor(red)
		c.FillRect(0, 0, 20, 10)
		c.SetCompositeOperation(op)
		c.SetFillColor(blue)
		c.FillRect(10, 0, 20, 10)
		return c.Image().NRGBAAt(x, 5)
	}
	var clear color.NRGBA
	for _, v := range []struct {
		op              canvas.CompositeOp
		left, mid, side color.NRGBA
	}{
		{canvas.SourceOver, red, blue, blue},
		{canvas.DestinationOver, red, red, blue},
		{canvas.SourceIn, clear, blue, clear},
		{canvas.SourceOut, clear, clear, blue},
		{canvas.Copy, clear, blue, blue},
		{canvas.DestinationIn, clear, red, clear},
		{canvas.DestinationOut, red, clear, clear},
		{canvas.Xor, red, clear, blue},
		{canvas.Lighter, red, color.NRGBA{255, 0, 255, 255}, blue},
		{canvas.Multiply, red, color.NRGBA{0, 0, 0, 255}, blue},
	} {
		if l, m, r := at(v.op, 5), at(v.op, 15), at(v.op, 25); l != v.left || m != v.mid || r != v.side {
			t.Errorf("op %d: %v %v %v", v.op, l, m, r)
		}
	}
}

func TestClipShadowFilter(t *testing.T) {
	c := canvas.New(100, 100)
	c.Save()
	c.BeginPath()
	c.Rect(0, 0, 50, 100)
	c.Clip(canvas.NonZero)
	c.SetFillColor(red)
	c.FillRect(0, 0, 100, 10)
	c.Restore()
	c.SetFillColor(red)
	if got := count(c.Image(), red); got != 500 {
		t.Errorf("clipped fill: %d pixels", got)
	}
	c.SetShadowColor(blue)
	c.SetShadowOffset(30, 0)
	c.FillRect(10, 40, 10, 10)
	if c.Image().NRGBAAt(45, 45) != blue || c.Image().NRGBAAt(15, 45) != red {
		t.Error("shadow offset")
	}
	// A shape outside the bitmap casts its shadow into it.
	c.SetShadowOffset(200, 0)
	c.FillRect(-190, 60, 10, 10)
	if c.Image().NRGBAAt(15, 65) != blue {
		t.Error("shadow from outside")
	}
	c.SetShadowColor(color.Transparent)
	if err := c.SetFilter("invert(1) blur(0px)"); err != nil {
		t.Fatal(err)
	}
	c.FillRect(60, 80, 10, 10)
	if got := c.Image().NRGBAAt(65, 85); got != (color.NRGBA{0, 255, 255, 255}) {
		t.Errorf("invert: %v", got)
	}
	if err := c.SetFilter("blur(-1px)"); err == nil || c.Filter() != "invert(1) blur(0px)" {
		t.Error("an invalid filter was taken")
	}
}

func TestImagesAndPixels(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, red)
	src.SetNRGBA(1, 0, green)
	c := canvas.New(20, 20)
	c.SetImageSmoothing(false)
	if err := c.DrawImageScaled(src, 0, 0, 20, 20); err != nil {
		t.Fatal(err)
	}
	if count(c.Image(), red) != 100 || count(c.Image(), green) != 100 {
		t.Error("scaled image")
	}
	got, err := c.ImageData(image.Rect(-1, -1, 1, 1))
	if err != nil || got.NRGBAAt(0, 0) != red || got.NRGBAAt(-1, -1) != (color.NRGBA{}) {
		t.Errorf("image data %v %v", got, err)
	}
	half := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	half.SetNRGBA(0, 0, color.NRGBA{100, 101, 102, 3})
	if err := c.PutImageData(half, 5, 5); err != nil || c.Image().NRGBAAt(5, 5) != half.NRGBAAt(0, 0) {
		t.Errorf("put image data rounds: %v", c.Image().NRGBAAt(5, 5))
	}
	p, err := canvas.NewPattern(src, canvas.Repeat)
	if err != nil {
		t.Fatal(err)
	}
	c.Reset()
	c.SetImageSmoothing(false)
	c.SetFillStyle(p)
	c.FillRect(0, 0, 20, 20)
	if count(c.Image(), red) != 100 {
		t.Errorf("pattern: %d red", count(c.Image(), red))
	}
	for mt, prefix := range map[string]string{"image/png": "data:image/png;base64,iVBORw0KGgo", "image/jpeg": "data:image/jpeg;base64,/9j/", "image/webp": "data:image/webp;base64,UklGR", "image/gif": "data:image/png;base64,"} {
		u, err := c.DataURL(mt, -1)
		if err != nil || !strings.HasPrefix(u, prefix) {
			t.Errorf("%s: %.40s %v", mt, u, err)
		}
	}
}

func TestParse(t *testing.T) {
	for s, want := range map[string]color.NRGBA{"red": red, "#00f": blue, "rgb(0 255 0)": green, "transparent": {}, "#010203": {1, 2, 3, 255}, "currentcolor": {0, 0, 0, 255}, "hwb(0 0% 0%)": red} {
		if got, err := canvas.ParseColor(s); err != nil || got != want {
			t.Errorf("%q: %v %v", s, got, err)
		}
	}
	for _, s := range []string{"", "nope", "red;x:y", "rgb(", "inherit"} {
		if _, err := canvas.ParseColor(s); err == nil {
			t.Errorf("%q was taken for a colour", s)
		}
	}
	c := canvas.New(10, 10)
	for _, f := range []string{"bold 20px serif", "italic 1em/2 'Some Font', monospace", "0px serif", "7.375px monospace"} {
		if err := c.SetFont(f); err != nil {
			t.Errorf("font %q: %v", f, err)
		}
	}
	for _, f := range []string{"", "nonsense", "12px", "12px serif; color: red", "inherit"} {
		if c.SetFont(f) == nil {
			t.Errorf("%q was taken for a font", f)
		}
	}
	// Data is used up to the first error, as Path2D does.
	p, err := canvas.ParsePath("M0 0H10V10H0Z L oops")
	if err == nil || p.Empty() || !c.IsPointInPath(p, 5, 5, canvas.NonZero) {
		t.Errorf("partial path: %v", err)
	}
	p, err = canvas.ParsePath("M2 5a3 3 0 006 0 3 3 0 00-6 0z")
	if err != nil || !c.IsPointInPath(p, 5, 7, canvas.NonZero) || c.IsPointInPath(p, 0.5, 5, canvas.NonZero) {
		t.Errorf("arcs: %v", err)
	}
}

// ink returns the box of the painted pixels and how many are coloured.
func ink(img *image.NRGBA) (box image.Rectangle, chroma int) {
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			p := img.NRGBAAt(x, y)
			if p.A > 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
				if int(max(p.R, p.G, p.B))-int(min(p.R, p.G, p.B)) > 150 {
					chroma++
				}
			}
		}
	}
	return
}

func hasColorEmoji() bool {
	sys := sysfont.New()
	return sys.Installed("Noto Color Emoji") || sys.Installed("Apple Color Emoji") || sys.Installed("Segoe UI Emoji")
}

func TestTextInkMatchesMeasure(t *testing.T) {
	for name, s := range map[string]string{
		"latin": "Canvas", "arabic": "مرحبا", "hebrew": "שלום", "devanagari": "नमस्ते", "thai": "สวัสดี", "cjk": "漢字かな", "emoji": "😀🎨",
	} {
		fonts := onerender.NewRegisteredFonts()
		fonts.SetSystemFonts(sysfont.New())
		c := canvas.New(400, 60, canvashook.Option(canvashook.Host{Fonts: fonts}).(canvas.Option))
		if err := c.SetFont("32px sans-serif"); err != nil {
			t.Fatal(err)
		}
		m := c.MeasureText(s)
		c.FillText(s, 0, 40)
		box, chroma := ink(c.Image())
		t.Logf("%s: width %.1f ink %v chroma %d", name, m.Width, box, chroma)
		if dir := os.Getenv("CAPTURE_DIR"); dir != "" {
			var b bytes.Buffer
			if err := png.Encode(&b, c.Image()); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "ink-"+name+".png"), b.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// One advance per character, roughly: text read as bytes would be far
		// wider. Some emoji fonts advance close to 1.4 em, hence 1.5.
		if limit := 48 * float64(len([]rune(s))); box.Empty() || m.Width > limit {
			t.Errorf("%s: width %.1f, ink %v", name, m.Width, box)
			continue
		}
		if name == "emoji" && chroma < 100 && hasColorEmoji() {
			t.Errorf("emoji drawn without colour: %d", chroma)
		}
		if math.Abs(float64(box.Max.X)-m.ActualBoundingBoxRight) > 2 || math.Abs(float64(40-box.Min.Y)-m.ActualBoundingBoxAscent) > 2 {
			t.Errorf("%s: ink %v, measured right %.1f ascent %.1f", name, box, m.ActualBoundingBoxRight, m.ActualBoundingBoxAscent)
		}
		if float64(box.Max.X) > m.Width+4 {
			t.Errorf("%s: ink past the advance %.1f", name, m.Width)
		}
	}
}

func TestTextAlignMaxWidthStroke(t *testing.T) {
	c := canvas.New(300, 60)
	c.SetFont("32px sans-serif")
	w := c.MeasureText("Canvas").Width
	c.SetTextAlign(canvas.AlignRight)
	c.FillText("Canvas", 300, 40)
	box, _ := ink(c.Image())
	if box.Max.X > 300 || float64(box.Min.X) < 300-w-2 {
		t.Errorf("right aligned ink %v, width %.1f", box, w)
	}
	c.Reset()
	c.SetFont("32px sans-serif")
	c.SetTextBaseline(canvas.BaselineTop)
	c.FillText("Canvas", 0, 0, 40)
	box, _ = ink(c.Image())
	if box.Max.X > 41 || box.Min.Y > 12 {
		t.Errorf("squeezed ink %v", box)
	}
	c.Reset()
	c.SetFont("32px sans-serif")
	c.SetStrokeColor(red)
	c.StrokeText("O", 10, 40)
	if box, _ = ink(c.Image()); box.Empty() {
		t.Error("strokeText drew nothing")
	}
}

func FuzzParsePath(f *testing.F) {
	for _, s := range []string{"M0 0L10 10z", "m1-2.5.5e2 3a1 1 0 1110 10", "M0 0Q1 1 2 2T3 3C1 1 1 1 1 1S2 2 2 2z", "M", "L1 1", "M0 0 1e999 1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 4096 {
			return
		}
		p, _ := canvas.ParsePath(s)
		c := canvas.New(16, 16)
		c.FillPath(p, canvas.EvenOdd)
		c.StrokePath(p)
	})
}

func FuzzSettings(f *testing.F) {
	for _, s := range []string{"red", "bold 12px serif", "blur(2px) drop-shadow(1px 1px red)", "rgb(1,2,3", "hsl(1turn 2% 3%)", "url(#a) sepia(50%)"} {
		f.Add(s)
	}
	// One font set for every input: finding the system's fonts is slow.
	fonts := onerender.NewRegisteredFonts()
	f.Fuzz(func(t *testing.T, s string) {
		c := canvas.New(16, 16, canvashook.Option(canvashook.Host{Fonts: fonts}).(canvas.Option))
		canvas.ParseColor(s)
		c.SetFont(s)
		c.SetFilter(s)
		c.FillText("a", 1, 10)
	})
}

func BenchmarkFillRect(b *testing.B) {
	c := canvas.New(800, 600)
	c.SetFillColor(red)
	b.ReportAllocs()
	for b.Loop() {
		c.FillRect(10, 10, 200, 100)
	}
}

func BenchmarkShadowedArc(b *testing.B) {
	c := canvas.New(800, 600)
	c.SetShadowColor(blue)
	c.SetShadowBlur(8)
	b.ReportAllocs()
	for b.Loop() {
		c.BeginPath()
		c.Arc(100, 100, 60, 0, 2*math.Pi, false)
		c.Fill(canvas.NonZero)
	}
}

func BenchmarkFillText(b *testing.B) {
	c := canvas.New(800, 100)
	c.SetFont("16px sans-serif")
	b.ReportAllocs()
	for b.Loop() {
		c.FillText("The quick brown fox jumps over the lazy dog", 10, 40)
	}
}

func BenchmarkMeasureTextUncached(b *testing.B) {
	c := canvas.New(800, 100)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		c.MeasureText(fmt.Sprint("item ", i))
	}
}

// Strings set one after another on the same context measure as on a new one.
func TestTextReuse(t *testing.T) {
	c := canvas.New(200, 50)
	for _, s := range []string{"iiii", "WWWW", "", "a b ", "<b>&amp;", "iiii"} {
		fresh := canvas.New(200, 50).MeasureText(s)
		if got := c.MeasureText(s); got != fresh {
			t.Errorf("%q: %+v, a new context gives %+v", s, got, fresh)
		}
	}
}
