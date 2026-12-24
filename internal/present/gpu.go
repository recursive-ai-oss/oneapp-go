package present

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"sync"

	"recursiveai.org/go/oneapp/internal/gpu2d"
	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/placement"
)

// Reason says why a window is not drawn by the GPU, as the harness reports it.
type Reason string

// The reasons.
const (
	// ReasonNone means the GPU is used.
	ReasonNone Reason = ""
	// ReasonRequested means the app asked for the CPU.
	ReasonRequested Reason = "Requested"
	// ReasonEnvironment means ONEAPP_PRESENTER=cpu was set; it wins over the app's choice.
	ReasonEnvironment Reason = "Environment"
	// ReasonTransparent means the window shows what is behind it, which is
	// drawn on the CPU.
	ReasonTransparent Reason = "Transparent"
	// ReasonNoGPUDevice means no graphics device could be made.
	ReasonNoGPUDevice Reason = "NoGpuDevice"
	// ReasonGPUFailed means creating the GPU renderer, drawing or reading a
	// frame failed: the window moved to the CPU once and stays there.
	ReasonGPUFailed Reason = "GpuFailed"
)

// Status is what a presenter reports about itself.
type Status struct {
	Kind Kind
	// Reason is why the kind is not GPU ("" when it is).
	Reason Reason
	// Detail is the error text of a failure.
	Detail string
}

// ErrUnavailable is returned by SimulateLoss when the window has no GPU device.
var ErrUnavailable = errors.New("present: the window is not drawn by the GPU")

// Options choose and configure the presenter of one window.
type Options struct {
	CPUOptions
	// GPU asks for the graphics device first. Without a Target (a headless
	// window) there is nothing to show frames on and the CPU draws offscreen.
	GPU bool
	// CPUReason is reported when GPU is false: ReasonRequested or ReasonEnvironment.
	CPUReason Reason
}

// New returns the presenter of a window: the GPU's when asked for and a
// device exists, the CPU's otherwise. The result reports why through
// [StatusOf], and moves to the CPU once if the device fails later.
func New(o Options) Presenter {
	a := &auto{opt: o.CPUOptions}
	a.cpu = NewCPU(o.CPUOptions)
	switch {
	case !o.GPU:
		a.st = Status{Kind: CPU, Reason: o.CPUReason}
		if a.st.Reason == ReasonNone {
			a.st.Reason = ReasonRequested
		}
	case o.Target == nil:
		a.st = Status{Kind: CPU, Reason: ReasonNoGPUDevice, Detail: "no window to show frames on"}
	default:
		dev, err := acquireDevice(context.Background())
		if err != nil {
			a.st = Status{Kind: CPU, Reason: ReasonNoGPUDevice, Detail: err.Error()}
			break
		}
		scr, err := newScreen(dev.dev, o.Target)
		if err != nil {
			dev.release()
			a.st = Status{Kind: CPU, Reason: ReasonNoGPUDevice, Detail: err.Error()}
			break
		}
		a.gpu = &gpuPresenter{opt: o.CPUOptions, dev: dev, scr: scr}
		a.st = Status{Kind: GPU}
	}
	return a
}

// StatusOf reports a presenter's kind and the reason it is not the GPU.
func StatusOf(p Presenter) Status {
	if a, ok := p.(*auto); ok {
		return a.st
	}
	return Status{Kind: p.Kind()}
}

// SimulateLoss marks the shared graphics device lost, as a driver reset would,
// and moves this window to the CPU. Other windows move as they next draw.
// It returns ErrUnavailable when the presenter is not the GPU's.
func SimulateLoss(p Presenter) (before, after Status, err error) {
	a, ok := p.(*auto)
	if !ok || a.gpu == nil {
		return StatusOf(p), StatusOf(p), ErrUnavailable
	}
	before = a.st
	a.gpu.dev.simulateLoss()
	a.fallback(errors.New("device lost (simulated)"))
	return before, a.st, nil
}

// auto is the presenter windows use: the GPU while it works, then the CPU.
type auto struct {
	opt    CPUOptions
	gpu    *gpuPresenter // nil once on the CPU
	cpu    Presenter
	st     Status
	frames int
	full   bool // the next frame must be drawn whole (after a switch)
}

func (a *auto) Kind() Kind { return a.st.Kind }

func (a *auto) Frames() int {
	if a.gpu != nil {
		return a.frames + a.gpu.frames
	}
	return a.frames + a.cpu.Frames()
}

func (a *auto) Close() {
	if a.gpu != nil {
		a.gpu.close()
		a.gpu = nil
	}
	a.cpu.Close()
}

func (a *auto) Image() *image.NRGBA {
	if a.gpu != nil {
		return a.gpu.image()
	}
	return a.cpu.Image()
}

func (a *auto) Present(ctx context.Context, f native.Frame, dpr float64) error {
	if a.gpu != nil {
		err := a.gpu.present(ctx, f, dpr)
		if err == nil {
			return nil
		}
		var te *targetError
		if errors.As(err, &te) || ctx.Err() != nil {
			return err
		}
		a.fallback(err)
	}
	if a.full {
		f.Full, f.Empty, a.full = true, false, false
	}
	return a.cpu.Present(ctx, f, dpr)
}

// fallback moves the window to the CPU for good.
func (a *auto) fallback(err error) {
	if a.gpu == nil {
		return
	}
	a.frames += a.gpu.frames
	a.gpu.close()
	a.gpu = nil
	a.st = Status{Kind: CPU, Reason: ReasonGPUFailed, Detail: err.Error()}
	a.full = true
	fmt.Fprintf(os.Stderr, "oneapp: the GPU presenter failed (%v); this window is drawn on the CPU from now on\n", err)
}

// targetError wraps an error of the window the frame was shown on, which is
// not the GPU's fault.
type targetError struct{ err error }

func (e *targetError) Error() string { return e.err.Error() }
func (e *targetError) Unwrap() error { return e.err }

// sharedDevice is the one graphics device of the process, shared by every
// window and closed with the last.
type sharedDevice struct {
	dev  *onegpu.Device
	refs int
}

var shared struct {
	sync.Mutex
	d *sharedDevice
}

// acquireDevice returns the process's device, opening it for the first
// window. The CPU backend of onegpu does not count: it would draw slower than
// the rasterizer it stands in for.
func acquireDevice(ctx context.Context) (*sharedDevice, error) {
	shared.Lock()
	defer shared.Unlock()
	if d := shared.d; d != nil && d.dev.Err() == nil {
		d.refs++
		return d, nil
	}
	dev, err := onegpu.Open(ctx)
	if err != nil {
		return nil, err
	}
	if dev.Backend() == onegpu.BackendCPU {
		dev.Close()
		return nil, errors.New("only the software backend of onegpu is available")
	}
	shared.d = &sharedDevice{dev: dev, refs: 1}
	return shared.d, nil
}

func (d *sharedDevice) release() {
	shared.Lock()
	defer shared.Unlock()
	d.refs--
	if d.refs == 0 {
		d.dev.Close()
		if shared.d == d {
			shared.d = nil
		}
	}
}

func (d *sharedDevice) simulateLoss() { d.dev.SimulateLoss() }

// screen shows a renderer's frames on a window without reading them back.
type screen interface {
	show(context.Context, *gpu2d.Renderer) error
	close()
}

// gpuPresenter draws with gpu2d. Where the window system takes a swapchain
// (the layer of a macOS window) the frame stays on the device; elsewhere the
// damaged part is read back into the window's pixel buffer.
type gpuPresenter struct {
	opt    CPUOptions
	dev    *sharedDevice
	r      *gpu2d.Renderer
	scr    screen // nil: frames go through the window's pixel path
	w, h   int
	dpr    float64
	buf    []byte // BGRA, premultiplied, the whole frame
	raw    []byte
	frames int
	img    *image.NRGBA
}

func (g *gpuPresenter) close() {
	if g.scr != nil {
		g.scr.close()
		g.scr = nil
	}
	if g.r != nil {
		g.r.Close()
		g.r = nil
	}
	if g.dev != nil {
		g.dev.release()
		g.dev = nil
	}
}

func (g *gpuPresenter) present(ctx context.Context, f native.Frame, dpr float64) error {
	if f.List == nil {
		return errors.New("present: no display list")
	}
	if err := g.dev.dev.Err(); err != nil {
		return err
	}
	w, h := g.opt.Target.PixelSize()
	if w <= 0 || h <= 0 {
		return nil
	}
	full := f.Full || g.r == nil || g.w != w || g.h != h || g.dpr != dpr
	if f.Empty && !full {
		return nil
	}
	if full {
		if g.r == nil || g.w != w || g.h != h {
			if g.r != nil {
				g.r.Close()
			}
			r, err := gpu2d.New(g.dev.dev, w, h, gpu2d.Options{DevicePixelRatio: dpr, Images: g.opt.Images, Background: background(g.opt.Background)})
			if err != nil {
				g.r = nil
				return err
			}
			g.r = r
			g.buf = make([]byte, w*h*4)
		}
		g.r.SetDevicePixelRatio(dpr)
		g.w, g.h, g.dpr = w, h, dpr
	}
	region := f.Damage
	if full {
		region = image.Rect(0, 0, w, h)
	}
	region = region.Intersect(image.Rect(0, 0, w, h))
	if err := g.r.Draw(ctx, f.List, region); err != nil {
		return err
	}
	g.img = nil
	g.frames++
	if g.scr != nil {
		return g.scr.show(ctx, g.r)
	}
	// Read the region back: RGBA8, tightly packed, to the window's BGRA.
	n := region.Dx() * region.Dy() * 4
	if cap(g.raw) < n {
		g.raw = make([]byte, n)
	}
	raw := g.raw[:n]
	if err := g.r.ReadRegion(ctx, region, raw); err != nil {
		return err
	}
	stride := w * 4
	rs := region.Dx() * 4
	for y := region.Min.Y; y < region.Max.Y; y++ {
		src := raw[(y-region.Min.Y)*rs : (y-region.Min.Y+1)*rs]
		dst := g.buf[y*stride+region.Min.X*4 : y*stride+region.Max.X*4]
		for i := 0; i+3 < len(src); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
		}
	}
	fr := oneplatform.Frame{Pix: g.buf, Width: w, Height: h, Stride: stride}
	if !full {
		fr.Damage = []placement.Rect{{X: region.Min.X, Y: region.Min.Y, Width: region.Dx(), Height: region.Dy()}}
	}
	if err := g.opt.Target.Present(fr); err != nil {
		return &targetError{err}
	}
	return nil
}

// image reads the whole frame back for captures.
func (g *gpuPresenter) image() *image.NRGBA {
	if g.r == nil {
		return nil
	}
	if g.img == nil {
		img, err := g.r.Read(context.Background())
		if err != nil {
			return nil
		}
		g.img = img
	}
	return g.img
}

// background converts the presenter's clear colour; nil is opaque white. The
// GPU frame is opaque, so only the colour of the background is used.
func background(c color.Color) color.NRGBA {
	if c == nil {
		return color.NRGBA{255, 255, 255, 255}
	}
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	n.A = 255
	return n
}
