// Package present puts the display list of a page on screen. A Presenter owns
// the pixels of one window: the CPU presenter rasterizes with onerender and
// hands BGRA frames to the window system; a GPU presenter draws the same list
// on the graphics device and falls back to this one when none exists.
package present

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/placement"
	"recursiveai.org/go/onerender/raster"
)

// Kind names a presenter as the harness reports it.
type Kind string

// The presenters.
const (
	CPU  Kind = "cpu"
	GPU  Kind = "gpu"
	None Kind = "none"
)

// Target is where finished pixels go; *oneplatform.Window is one.
type Target interface {
	// PixelSize is the content size in physical pixels.
	PixelSize() (w, h int)
	// Present shows a BGRA frame with premultiplied alpha.
	Present(oneplatform.Frame) error
}

// Presenter draws frames of one window.
type Presenter interface {
	// Kind says which drawing this is.
	Kind() Kind
	// Present draws the frame. A frame with Empty set draws nothing.
	Present(ctx context.Context, f native.Frame, dpr float64) error
	// Image returns the last frame drawn, in device pixels (the window's back
	// buffer). The image belongs to the presenter and is valid until the next
	// Present.
	Image() *image.NRGBA
	// Frames counts frames drawn.
	Frames() int
	// Close releases the presenter's resources.
	Close()
}

// ErrNoTarget is returned by a presenter with no window to draw on.
var ErrNoTarget = errors.New("present: no window to present on")

// CPUOptions configure a CPU presenter.
type CPUOptions struct {
	// Background is what the surface is cleared to; nil is opaque white.
	Background color.Color
	// Images supplies the pixels behind image items (the page is one).
	Images raster.PixelSource
	// Target is the window; nil draws offscreen only (headless).
	Target Target
}

type cpu struct {
	opt    CPUOptions
	img    *image.NRGBA
	buf    []byte
	frames int
}

// NewCPU returns the CPU presenter.
func NewCPU(opt CPUOptions) Presenter { return &cpu{opt: opt} }

func (c *cpu) Kind() Kind          { return CPU }
func (c *cpu) Image() *image.NRGBA { return c.img }
func (c *cpu) Frames() int         { return c.frames }
func (c *cpu) Close()              { c.img, c.buf = nil, nil }

func (c *cpu) Present(ctx context.Context, f native.Frame, dpr float64) error {
	if f.List == nil {
		return errors.New("present: no display list")
	}
	w, h := f.Damage.Max.X, f.Damage.Max.Y
	if c.opt.Target != nil {
		w, h = c.opt.Target.PixelSize()
	} else if c.img != nil && !f.Full {
		w, h = c.img.Rect.Dx(), c.img.Rect.Dy()
	}
	if w <= 0 || h <= 0 {
		return nil
	}
	full := f.Full || c.img == nil || c.img.Rect.Dx() != w || c.img.Rect.Dy() != h
	if f.Empty && !full {
		return nil
	}
	ro := raster.Options{DevicePixelRatio: dpr, Background: c.opt.Background, Images: c.opt.Images}
	region := f.Damage
	if full {
		c.img = image.NewNRGBA(image.Rect(0, 0, w, h))
		c.buf = make([]byte, w*h*4)
		region = c.img.Rect
		// A fresh image is transparent; the surface starts as the page background.
		bg := c.opt.Background
		if bg == nil {
			bg = color.White
		}
		draw.Draw(c.img, c.img.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
		if err := raster.DrawContext(ctx, c.img, f.List, ro); err != nil {
			return err
		}
	} else if err := raster.DrawRegionContext(ctx, c.img, region, f.List, ro); err != nil {
		return err
	}
	c.frames++
	if c.opt.Target == nil {
		return nil
	}
	// The window wants BGRA with premultiplied alpha; the surface is opaque
	// unless the page paints translucent pixels over a transparent background.
	region = region.Intersect(c.img.Rect)
	stride := w * 4
	for y := region.Min.Y; y < region.Max.Y; y++ {
		src := c.img.Pix[y*c.img.Stride+region.Min.X*4 : y*c.img.Stride+region.Max.X*4]
		dst := c.buf[y*stride+region.Min.X*4 : y*stride+region.Max.X*4]
		for i := 0; i+3 < len(src); i += 4 {
			r, g, b, a := uint32(src[i]), uint32(src[i+1]), uint32(src[i+2]), uint32(src[i+3])
			if a != 255 {
				r, g, b = (r*a+127)/255, (g*a+127)/255, (b*a+127)/255
			}
			dst[i], dst[i+1], dst[i+2], dst[i+3] = byte(b), byte(g), byte(r), byte(a)
		}
	}
	fr := oneplatform.Frame{Pix: c.buf, Width: w, Height: h, Stride: stride}
	if !full {
		fr.Damage = []placement.Rect{{X: region.Min.X, Y: region.Min.Y, Width: region.Dx(), Height: region.Dy()}}
	}
	return c.opt.Target.Present(fr)
}
