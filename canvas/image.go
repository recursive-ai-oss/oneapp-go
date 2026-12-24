package canvas

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"strings"

	"recursiveai.org/go/oneimage"
)

// DrawImage draws img with its top left corner at (x, y), at its own size.
func (c *Context) DrawImage(img image.Image, x, y float64) error {
	if img == nil {
		return ErrImage
	}
	b := img.Bounds()
	return c.DrawImageRect(img, b, x, y, float64(b.Dx()), float64(b.Dy()))
}

// DrawImageScaled draws the whole of img into the rectangle at (x, y) of w by h.
func (c *Context) DrawImageScaled(img image.Image, x, y, w, h float64) error {
	if img == nil {
		return ErrImage
	}
	return c.DrawImageRect(img, img.Bounds(), x, y, w, h)
}

// DrawImageRect draws the part src of img, in img's own coordinates, into the
// rectangle at (x, y) of w by h; a negative size is measured leftwards or
// upwards. The part of src outside img is left out, and so is the part of the
// rectangle it would have filled.
func (c *Context) DrawImageRect(img image.Image, src image.Rectangle, x, y, w, h float64) error {
	c.before()
	if img == nil {
		return ErrImage
	}
	if !finite(x, y, w, h) {
		return nil
	}
	if w < 0 {
		x, w = x+w, -w
	}
	if h < 0 {
		y, h = y+h, -h
	}
	in := src.Intersect(img.Bounds())
	if in.Empty() || w == 0 || h == 0 {
		return nil
	}
	sx, sy := w/float64(src.Dx()), h/float64(src.Dy())
	x, y = x+float64(in.Min.X-src.Min.X)*sx, y+float64(in.Min.Y-src.Min.Y)*sy
	w, h = float64(in.Dx())*sx, float64(in.Dy())*sy
	pix, err := premultiplied(img, in)
	if err != nil {
		return err
	}
	var p Path
	p.rect(c.m, x, y, w, h)
	// The picture's pixels, laid over the destination rectangle.
	paint := &picture{src: pix, x: x, y: y, sx: 1 / sx, sy: 1 / sy, smooth: c.smooth}
	c.fillDevice(&p, NonZero, paint)
	return nil
}

type picture struct {
	src          *image.RGBA
	x, y, sx, sy float64
	smooth       bool
}

func (p *picture) shade(x, y float64) [4]float32 {
	return sample(p.src, p.src.Rect, (x-p.x)*p.sx, (y-p.y)*p.sy, p.smooth, false, false)
}

// ImageData returns a copy of the pixels of r, with straight alpha, as
// getImageData does. Pixels outside the bitmap are transparent black. The
// result keeps r's bounds.
func (c *Context) ImageData(r image.Rectangle) (*image.NRGBA, error) {
	c.before()
	r = r.Canon()
	if r.Empty() || !sizeOK(r.Dx(), r.Dy()) {
		return nil, fmt.Errorf("%w: %v", ErrImage, r)
	}
	out := image.NewNRGBA(r)
	if c.dev != nil {
		c.dev.pixels(out)
		return out, nil
	}
	in := r.Intersect(c.img.Rect)
	for y := in.Min.Y; y < in.Max.Y; y++ {
		copy(out.Pix[out.PixOffset(in.Min.X, y):], c.img.Pix[c.img.PixOffset(in.Min.X, y):][:in.Dx()*4])
	}
	return out, nil
}

// PutImageData writes the pixels of img with its top left corner at the bitmap
// pixel (x, y), replacing what was there: the transform, clip, alpha, shadow and
// compositing do not apply.
func (c *Context) PutImageData(img image.Image, x, y int) error {
	c.before()
	if img == nil {
		return ErrImage
	}
	b := img.Bounds()
	dst := image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(b.Size())}
	in := dst.Intersect(c.img.Rect)
	if in.Empty() {
		return nil
	}
	sp := b.Min.Add(in.Min.Sub(dst.Min))
	if c.dev != nil {
		tile := image.NewNRGBA(image.Rect(0, 0, in.Dx(), in.Dy()))
		if n, ok := img.(*image.NRGBA); ok {
			for row := range in.Dy() {
				copy(tile.Pix[row*tile.Stride:][:tile.Stride], n.Pix[n.PixOffset(sp.X, sp.Y+row):])
			}
		} else {
			draw.Draw(tile, tile.Rect, img, sp, draw.Src)
		}
		c.dev.put(tile, in.Min)
		c.dirty()
		return nil
	}
	if n, ok := img.(*image.NRGBA); ok {
		// Straight to straight, byte for byte: draw would round through
		// premultiplied colour.
		if &n.Pix[0] == &c.img.Pix[0] {
			n = &image.NRGBA{Pix: bytes.Clone(n.Pix), Stride: n.Stride, Rect: n.Rect}
		}
		for row := range in.Dy() {
			copy(c.img.Pix[c.img.PixOffset(in.Min.X, in.Min.Y+row):][:in.Dx()*4], n.Pix[n.PixOffset(sp.X, sp.Y+row):])
		}
	} else {
		draw.Draw(c.img, in, img, sp, draw.Src)
	}
	if c.opaque {
		for y := in.Min.Y; y < in.Max.Y; y++ {
			for x := in.Min.X; x < in.Max.X; x++ {
				c.img.Pix[c.img.PixOffset(x, y)+3] = 255
			}
		}
	}
	c.dirty()
	return nil
}

// Encode writes the bitmap in the format of the media type: "image/jpeg" or
// "image/webp", and PNG for anything else, as toBlob does. quality, from 0 to 1,
// is for JPEG and WebP; other values choose their defaults, 0.92 and 0.8.
// Transparent areas of a JPEG come out black.
func (c *Context) Encode(w io.Writer, mediaType string, quality float64) error {
	c.before()
	if c.img.Rect.Empty() {
		return fmt.Errorf("%w: the bitmap is empty", ErrImage)
	}
	if c.dev != nil {
		_, data, _ := strings.Cut(c.dev.dataURL(strings.ToLower(mediaType), quality), ",")
		b, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrImage, err)
		}
		_, err = w.Write(b)
		return err
	}
	q := func(def float64) int {
		if !(quality >= 0 && quality <= 1) {
			quality = def
		}
		return max(1, int(math.Round(quality*100)))
	}
	switch strings.ToLower(mediaType) {
	case "image/jpeg":
		flat := image.NewNRGBA(c.img.Rect)
		draw.Draw(flat, flat.Rect, image.NewUniform(color.Black), image.Point{}, draw.Src)
		draw.Draw(flat, flat.Rect, c.img, image.Point{}, draw.Over)
		return oneimage.EncodeJPEG(w, flat, &oneimage.JPEGOptions{Quality: q(0.92)})
	case "image/webp":
		return oneimage.EncodeWebP(w, c.img, &oneimage.WebPOptions{Quality: q(0.8)})
	}
	return oneimage.EncodePNG(w, c.img, nil)
}

// DataURL returns the bitmap as a data: URL, as toDataURL does, in the format
// Encode chooses for mediaType. An empty bitmap gives "data:,".
func (c *Context) DataURL(mediaType string, quality float64) (string, error) {
	c.before()
	if c.img.Rect.Empty() {
		return "data:,", nil
	}
	if c.dev != nil {
		return c.dev.dataURL(strings.ToLower(mediaType), quality), nil
	}
	t := strings.ToLower(mediaType)
	if t != "image/jpeg" && t != "image/webp" {
		t = "image/png"
	}
	var b bytes.Buffer
	if err := c.Encode(&b, t, quality); err != nil {
		return "", err
	}
	return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}
