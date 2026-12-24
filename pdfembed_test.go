package oneapp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/native"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/pdfembed"
	"recursiveai.org/go/onerender"
)

// testPDF writes n pages of 300 by 400 points, each with a rectangle: red on
// odd pages, blue on even ones.
func testPDF(n int) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := ""
	for i := range n {
		kids += fmt.Sprintf("%d 0 R ", 3+2*i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, n))
	for i := range n {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 400] /Contents %d 0 R >>", 4+2*i))
		c := [2]string{"1 0 0", "0 0 1"}[i%2] + " rg 0 100 300 200 re f"
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

// countingViewer records which pages were drawn.
type countingViewer struct {
	oneapp.DocumentViewer
	rendered map[int]int
}

func (v countingViewer) OpenDocument(data []byte) (oneapp.ViewedDocument, error) {
	d, err := v.DocumentViewer.OpenDocument(data)
	if err != nil {
		return nil, err
	}
	return countingDocument{d, v.rendered}, nil
}

type countingDocument struct {
	oneapp.ViewedDocument
	rendered map[int]int
}

func (d countingDocument) RenderPage(i int) (*image.NRGBA, error) {
	d.rendered[i]++
	return d.ViewedDocument.RenderPage(i)
}

func colored(img *image.NRGBA, r image.Rectangle, c color.NRGBA) (n int) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.NRGBAAt(x, y) == c {
				n++
			}
		}
	}
	return
}

func step(t *testing.T, app *oneapp.App) {
	t.Helper()
	for range 20 {
		if _, err := app.Step(context.Background(), 5*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEmbeddedPDF(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	for name, data := range map[string][]byte{
		filepath.Join(dir, "two.pdf"): testPDF(2), filepath.Join(dir, "long.pdf"): testPDF(60),
		filepath.Join(outside, "secret.pdf"): testPDF(2),
	} {
		if err := os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "secret.pdf"), filepath.Join(dir, "link.pdf")); err != nil {
		t.Log("no symlinks here:", err)
	}
	fileURL := func(p string) string {
		// A Windows path starts at its drive; the URL puts a slash before it.
		return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(p), "/")}).String()
	}
	html := `<body style="margin:0;background:#fff">` +
		`<embed id=e src="two.pdf" type="application/pdf" style="position:absolute;left:0;top:0;width:300px;height:260px">` +
		`<object id=o data="two.pdf#page=2" type="application/pdf" style="position:absolute;left:320px;top:0;width:300px;height:260px"></object>` +
		`<iframe src="` + fileURL(filepath.Join(outside, "secret.pdf")) + `" style="position:absolute;left:0;top:300px;width:300px;height:260px;border:0"></iframe>` +
		`<embed src="link.pdf" style="position:absolute;left:320px;top:300px;width:300px;height:260px">` +
		`<embed src="long.pdf#page=40" style="position:absolute;left:640px;top:0;width:300px;height:260px">`
	inner, err := pdfembed.New(pdfembed.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v := countingViewer{inner, map[int]int{}}
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.pdf"), oneapp.WithSize(960, 600),
		oneapp.WithBaseURL(fileURL(dir)+"/"), oneapp.WithHTML(html), oneapp.WithDocumentViewer(v))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	step(t, app)
	red, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	e, o := image.Rect(0, 0, 300, 260), image.Rect(320, 0, 620, 260)
	img, _ := app.Main().Capture(oneapp.CaptureWindow)
	if d := os.Getenv("CAPTURE_DIR"); d != "" {
		f, _ := os.Create(filepath.Join(d, "pdf.png"))
		pngEncode(f, img)
		f.Close()
	}
	if r, b := colored(img, e, red), colored(img, e, blue); r < 35000 || b != 0 {
		t.Errorf("embed: %d red, %d blue", r, b)
	}
	if r, b := colored(img, o, red), colored(img, o, blue); b < 35000 || r != 0 {
		t.Errorf("object at page 2: %d red, %d blue", r, b)
	}
	for _, r := range []image.Rectangle{image.Rect(0, 300, 300, 560), image.Rect(320, 300, 620, 560)} {
		if n := colored(img, r, red) + colored(img, r, blue); n != 0 {
			t.Errorf("a file outside the base folder was shown at %v", r)
		}
	}
	// Only pages that have been in view are drawn: 2 of the short document
	// (shared by two elements) and those around page 40 of the long one.
	if len(v.rendered) > 6 {
		t.Errorf("pages drawn: %v", v.rendered)
	}
	if v.rendered[39] == 0 {
		t.Errorf("page 40 was not drawn: %v", v.rendered)
	}
	app.Main().Page().(*native.Document).Wheel(150, 100, 0, 1500, false, onerender.Modifiers(0))
	app.Main().Invalidate()
	step(t, app)
	img, _ = app.Main().Capture(oneapp.CaptureWindow)
	if d := os.Getenv("CAPTURE_DIR"); d != "" {
		f, _ := os.Create(filepath.Join(d, "pdf-scrolled.png"))
		pngEncode(f, img)
		f.Close()
	}
	if r, b := colored(img, e, red), colored(img, e, blue); b < 35000 || r != 0 {
		t.Errorf("after scrolling: %d red, %d blue", r, b)
	}
}

func TestViewerRefusals(t *testing.T) {
	v, err := pdfembed.New(pdfembed.Options{MaxPages: 1, MaxBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []pdfembed.Options{{DPI: -1}, {DPI: 601}, {DPI: math.NaN()}, {MaxPages: -1}, {MaxBytes: -1}} {
		if _, err := pdfembed.New(o); !errors.Is(err, oneapp.ErrOutOfRange) {
			t.Errorf("%+v: %v", o, err)
		}
	}
	for name, data := range map[string][]byte{"empty": nil, "html": []byte("<p>hi</p>"), "big": testPDF(100)} {
		if _, err := v.OpenDocument(data); err == nil {
			t.Errorf("%s was opened", name)
		}
	}
	d, err := v.OpenDocument(testPDF(3))
	if err != nil || d.PageCount() != 1 {
		t.Fatalf("%v", err)
	}
	if size, err := d.PageSize(0); err != nil || size != image.Pt(600, 800) || d.PixelRatio() != 1.5 {
		t.Errorf("page size %v, %v", size, err)
	}
}
