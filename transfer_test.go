package oneapp

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/onerender"
)

func headlessPage(t *testing.T, html string, opts ...Option) (*App, *Window) {
	t.Helper()
	app, err := New(append([]Option{WithHeadless(true), WithID("org.example.t"), WithHTML(html), WithSize(400, 300)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	app.settle()
	return app, app.Main()
}

func TestPageLoadsLocalPictures(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	img.Set(0, 0, color.White)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a b.png"), b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	_, w := headlessPage(t, `<img id="rel" src="a%20b.png"><img id="abs" src="`+fileURL(filepath.Join(dir, "a b.png"))+`">`,
		WithBaseURL(fileURL(dir)+"/"))
	for _, sel := range []string{"#rel", "#abs"} {
		if r, ok := w.boundsOf(sel); !ok || r.Width != 40 || r.Height != 20 {
			t.Errorf("%s: bounds %v %v, want 40x20", sel, r, ok)
		}
	}
}

func TestLocalPathNamesOnlyLocalFiles(t *testing.T) {
	for _, ref := range []string{"http://host/a.png", "file://other.host/a.png", "../a.png", "/etc/hostname", "data:,x", ""} {
		if p, ok := localPath(ref); ok {
			t.Errorf("localPath(%q) = %q, want none", ref, p)
		}
	}
}

func FuzzURIList(f *testing.F) {
	f.Add([]byte("# c\r\nfile:///a/b\r\nhttp://x/\r\n"))
	f.Add([]byte("file://%zz\nfile:"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if n := len(uriListFiles(b)); n > maxTransferFiles {
			t.Fatalf("%d files", n)
		}
	})
}

func TestClipboardKeepsFormats(t *testing.T) {
	app, _ := headlessPage(t, `<p>x</p>`)
	c := clip{a: app.plat}
	d := onerender.NewDataTransfer()
	d.SetData("text/plain", "plain")
	d.SetData("text/html", "<b>rich</b>")
	c.WriteData(d)
	got := c.ReadData()
	if got.Data("text/plain") != "plain" || got.Data("text/html") != "<b>rich</b>" {
		t.Errorf("read %v %q %q", got.Types(), got.Data("text/plain"), got.Data("text/html"))
	}
	c.WriteText("only")
	if got := c.ReadData(); !slices.Equal(got.Types(), []string{"text/plain"}) {
		t.Errorf("after WriteText the types are %v", got.Types())
	}
}

func TestPinchZoomsFromWhereItBegan(t *testing.T) {
	app, w := headlessPage(t, `<div id="w" style="width:100vw;height:20px"></div>`)
	if err := w.SetZoom(2); err != nil {
		t.Fatal(err)
	}
	j := app.plat.Injector()
	j.Pinch(w.plat, event.GestureBegin, 1)
	j.Pinch(w.plat, event.GestureUpdate, 1.5)
	app.settle()
	if vw, _ := w.doc.Page().Viewport(); w.Zoom() != 3 || math.Abs(vw-400.0/3) > 0.01 {
		t.Errorf("zoom %v, viewport %v", w.Zoom(), vw)
	}
	j.Pinch(w.plat, event.GestureCancel, 1.5)
	app.settle()
	if w.Zoom() != 2 {
		t.Errorf("a cancelled pinch left zoom %v, want 2", w.Zoom())
	}
}

func TestPrintPDF(t *testing.T) {
	_, w := headlessPage(t, `<p>printed</p>`)
	var b bytes.Buffer
	n, err := w.PrintPDF(context.Background(), &b, PrintOptions{Paper: PaperLetter, Landscape: true})
	if err != nil || n != 1 || !strings.HasPrefix(b.String(), "%PDF-") {
		t.Fatalf("pages %d, %v, %d bytes", n, err, b.Len())
	}
}
