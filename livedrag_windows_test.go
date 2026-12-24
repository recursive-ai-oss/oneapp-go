package oneapp_test

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneplatform/capture"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/sysinput"
)

// Drags the window's right edge with the real pointer and takes pictures of the
// page while the button is still held. It moves the pointer, so it runs only
// when ONEPLATFORM_DRAG=1.
func TestPageIsDrawnDuringAnEdgeDrag(t *testing.T) {
	if os.Getenv("ONEPLATFORM_DRAG") != "1" {
		t.Skip("set ONEPLATFORM_DRAG=1 on a desktop nobody is using")
	}
	app, err := oneapp.New(oneapp.WithID("org.example.drag"), oneapp.WithSize(400, 300), oneapp.WithHTML(
		`<!doctype html><body style="margin:0;background:#00c800">`+
			`<div style="position:fixed;right:0;top:0;bottom:0;width:20px;background:#ffffff"></div></body>`))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	pump := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); {
			if _, err := app.Step(ctx, 10*time.Millisecond); err != nil {
				t.Fatal(err)
			}
		}
	}
	w := app.Main().Platform()
	if err := w.MoveTo(150, 150); err != nil {
		t.Fatal(err)
	}
	_ = w.Activate("")
	pump(2 * time.Second)
	if !w.Focused() {
		t.Fatal("the test's window is not the one in use")
	}
	in, err := sysinput.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	x, y := w.Position()
	pw, ph := w.PixelSize()
	gx, gy := x+pw+3, y+ph/2 // the resize border, outside the client area
	if err := in.MoveTo(ctx, gx, gy); err != nil {
		t.Fatal(err)
	}
	pump(200 * time.Millisecond)
	if err := in.Button(ctx, event.ButtonLeft, true); err != nil {
		t.Fatal(err)
	}
	defer in.Button(context.Background(), event.ButtonLeft, false)
	guard := time.AfterFunc(20*time.Second, func() { in.Button(context.Background(), event.ButtonLeft, false) })
	defer guard.Stop()
	for step := 1; step <= 12; step++ {
		if err := in.MoveTo(ctx, gx+25*step, gy); err != nil {
			t.Fatal(err)
		}
		pump(150 * time.Millisecond)
		if step%4 != 0 {
			continue
		}
		nw, nh := w.PixelSize()
		if nw < pw+25*step-10 {
			t.Fatalf("step %d: the window is %d wide, was %d: the edge is not being dragged", step, nw, pw)
		}
		img, err := capture.CaptureRect(ctx, image.Rect(x, y, x+nw, y+nh))
		if err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("ONEPLATFORM_TEST_PICTURES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "app-drag-"+strconv.Itoa(step)+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := img.WritePNG(f); err != nil {
				t.Error(err)
			}
			f.Close()
		}
		at := func(px int) [3]int {
			i := 4 * (img.Width*(img.Height/2) + px)
			return [3]int{int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])}
		}
		if bar, body := at(nw-10), at(nw-40); bar[0] < 240 || bar[2] < 240 || body[1] < 180 || body[0] > 20 || body[2] > 20 {
			t.Errorf("step %d, held: at the new edge %v, inside it %v (blue, green, red); want white and green", step, bar, body)
		}
	}
}
