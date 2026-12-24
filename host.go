package oneapp

import (
	"errors"
	"image"
	"image/color"
	"image/draw"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Rect is a rectangle in device pixels: on the desktop for a window or a
// display, in the window for an element (see the method that returns it).
// X and Y are the top left corner and Width and Height the size.
type Rect struct{ X, Y, Width, Height float64 }

// boundsOf returns the border box of the first element matching selector in
// physical pixels of the window (CSS pixels times the scale), and false when
// nothing matches or the element has no box. Call it from the UI goroutine.
func (w *Window) boundsOf(selector string) (Rect, bool) {
	n, err := w.doc.Ref().Query(selector)
	if err != nil || n == nil {
		return Rect{}, false
	}
	r, ok := w.doc.BoundingClientRect(n.ID())
	if !ok {
		return Rect{}, false
	}
	s := w.doc.Page().DevicePixelRatio()
	return Rect{r.X * s, r.Y * s, r.W * s, r.H * s}, true
}

// IsMain reports whether closing the window, as the last such window, ends the app.
func (w *Window) IsMain() bool { return w.isMain() }

// CanKeepAbove reports whether SetKeepAbove can work on this desktop.
func (w *Window) CanKeepAbove() bool { return w.plat.CanKeepAbove() }

// CanMinimize reports whether [Window.Minimize] works here.
func (w *Window) CanMinimize() bool { return w.app.cfg.Headless || w.plat.CanMinimize() }

// Errors raised by captures.
var (
	// ErrGPUUnavailable is returned by a GPU capture where the window is not drawn on a graphics device.
	ErrGPUUnavailable = errors.New("oneapp: no graphics device draws this window")
)

// CaptureSource says what a capture is read from.
type CaptureSource uint8

const (
	// CaptureAuto reads what the window shows, or renders the page on the CPU before the first frame.
	CaptureAuto CaptureSource = iota
	// CaptureWindow reads the pixels the presenter last drew.
	CaptureWindow
	// CaptureGPU reads the frame back from the graphics device.
	CaptureGPU
	// CaptureRaster renders the page again on the CPU, whatever draws the window.
	CaptureRaster
)

// pageCapture renders an HTML page on the CPU without opening a window.
func pageCapture(html string, width, height int, scale float64, setup func(Page)) (*image.NRGBA, error) {
	doc, err := native.New(native.Options{HTML: html, Page: onerender.Options{Width: float64(width), Height: float64(height), DevicePixelRatio: scale}})
	if err != nil {
		return nil, err
	}
	if setup != nil {
		setup(doc)
	}
	fr, err := doc.Paint()
	if err != nil {
		return nil, err
	}
	ro := raster.Options{DevicePixelRatio: scale, Images: doc.Page()}
	pw, ph := ro.Size(float64(width), float64(height))
	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	draw.Draw(img, img.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	if err := raster.Draw(img, fr.List, ro); err != nil {
		return nil, err
	}
	return img, nil
}

// PresenterStatus reports what draws the window, as [Window.Presenter] does,
// and why it is not the graphics device ("" when it is).
func (w *Window) PresenterStatus() (kind PresenterKind, reason string) {
	if w.app.cfg.Headless || w.pres == nil {
		return PresenterNone, ""
	}
	st := present.StatusOf(w.pres)
	return presenterKind(st.Kind), string(st.Reason)
}

// OpenWindows counts the windows that are not closed.
func (a *App) OpenWindows() int {
	n := 0
	for _, w := range a.windows {
		if !w.closed {
			n++
		}
	}
	return n
}
