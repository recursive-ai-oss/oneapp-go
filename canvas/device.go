package canvas

import "image"

// device is a bitmap someone else draws on: the canvas element of a browser.
// A context that has one keeps the drawing state and the current path as usual
// and rasterizes nothing; each operation is handed over whole, with the state
// it was made in, so the two sides cannot disagree.
type device interface {
	// fill takes a path in bitmap pixels; the paint is in user space.
	fill(s *state, p *Path, rule FillRule, paint Paint)
	// stroke takes a path that to maps into user space.
	stroke(s *state, p *Path, to Matrix, paint Paint)
	erase(s *state, p *Path)
	text(s *state, text string, x, y float64, maxWidth []float64, stroke bool)
	measure(s *state, text string) TextMetrics
	validFont(font string) bool
	validColor(color string) bool
	// pixels reads dst's bounds, transparent outside the bitmap.
	pixels(dst *image.NRGBA)
	put(src *image.NRGBA, at image.Point)
	dataURL(mediaType string, quality float64) string
	size() (width, height int)
	// resize also clears, even when the size does not change.
	resize(width, height int)
}

// clipStep is one call of Clip, replayed by a device.
type clipStep struct {
	path Path
	rule FillRule
}

func newDeviceContext(d device) *Context {
	c := &Context{dev: d, state: initialState()}
	w, h := d.size()
	c.alloc(w, h)
	// The element can be given a new size by the page at any time, which
	// resets the context (HTML Standard section 4.12.5).
	c.sync = func() {
		if w, h := d.size(); w != c.img.Rect.Dx() || h != c.img.Rect.Dy() {
			c.alloc(w, h)
			c.reset()
		}
	}
	return c
}
