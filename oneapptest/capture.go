package oneapptest

import (
	"errors"
	"fmt"
	"image"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/internal/inspect"
)

var (
	// ErrCaptureSize is matched by the error for captures of different sizes.
	ErrCaptureSize = errors.New("oneapptest: the captures differ in size")
	// ErrCaptureEmpty is matched by the error for a capture with no pixels.
	ErrCaptureEmpty = errors.New("oneapptest: the capture has no pixels")
)

// Difference summarises how two captures differ. Each pixel's difference is the
// largest difference of its four channels.
type Difference struct {
	// Max is the largest per-pixel difference, 0 to 255.
	Max int
	// Mean is the average per-pixel difference.
	Mean float64
	// Share is the fraction of pixels whose difference exceeds the tolerance.
	Share float64
}

// Compare measures how far got is from want. Pixels that differ by no more than
// tolerance do not count toward Share. It returns ErrCaptureSize for captures
// of different sizes and ErrCaptureEmpty for empty ones.
func Compare(got, want *image.NRGBA, tolerance int) (Difference, error) {
	a, b := got, want
	if a == nil || b == nil || a.Rect.Empty() || b.Rect.Empty() {
		return Difference{}, ErrCaptureEmpty
	}
	if a.Rect.Dx() != b.Rect.Dx() || a.Rect.Dy() != b.Rect.Dy() {
		return Difference{}, fmt.Errorf("%w: %dx%d and %dx%d", ErrCaptureSize, a.Rect.Dx(), a.Rect.Dy(), b.Rect.Dx(), b.Rect.Dy())
	}
	var d Difference
	var sum float64
	over := 0
	n := a.Rect.Dx() * a.Rect.Dy()
	for y := 0; y < a.Rect.Dy(); y++ {
		ra := a.Pix[y*a.Stride : y*a.Stride+a.Rect.Dx()*4]
		rb := b.Pix[y*b.Stride : y*b.Stride+b.Rect.Dx()*4]
		for x := 0; x < len(ra); x += 4 {
			m := 0
			for k := 0; k < 4; k++ {
				v := int(ra[x+k]) - int(rb[x+k])
				if v < 0 {
					v = -v
				}
				if v > m {
					m = v
				}
			}
			sum += float64(m)
			if m > d.Max {
				d.Max = m
			}
			if m > tolerance {
				over++
			}
		}
	}
	d.Mean = sum / float64(n)
	d.Share = float64(over) / float64(n)
	return d, nil
}

// PageOptions describe a page rendered without a window.
type PageOptions struct {
	// Width and Height are the viewport in CSS pixels (default 320 x 240).
	Width, Height int
	// Scale is the device pixel ratio (default 1).
	Scale float64
	// Setup runs once the page exists, before it is drawn.
	Setup func(oneapp.Page)
}

// PageCapture renders an HTML page on the CPU without opening a window.
func PageCapture(html string, o PageOptions) (*image.NRGBA, error) {
	if o.Width < 0 || o.Height < 0 || !(o.Scale >= 0) {
		return nil, fmt.Errorf("%w: a %d by %d page at scale %g", oneapp.ErrOutOfRange, o.Width, o.Height, o.Scale)
	}
	if o.Width == 0 {
		o.Width = 320
	}
	if o.Height == 0 {
		o.Height = 240
	}
	if o.Scale == 0 {
		o.Scale = 1
	}
	var setup any
	if o.Setup != nil {
		setup = o.Setup
	}
	c, err := inspect.PageCapture(html, o.Width, o.Height, o.Scale, setup)
	if err != nil {
		return nil, err
	}
	return c.(*image.NRGBA), nil
}
