package native

import "recursiveai.org/go/onerender"

// CaretRect returns the caret of the focused text control or editing host in
// viewport CSS pixels, and whether there is one.
func (d *Document) CaretRect() (onerender.Rect, bool) {
	r, ok := d.page.CaretRect()
	return d.toViewport(r), ok
}

// CompositionRect returns where the input method's composition starts, in
// viewport CSS pixels, and whether one is under way.
func (d *Document) CompositionRect() (onerender.Rect, bool) {
	r, ok := d.page.CompositionRect()
	// The engine answers in viewport pixels for a text control and in page
	// pixels for an editing host.
	if d.page.FocusedHost() != onerender.NoNode {
		r = d.toViewport(r)
	}
	return r, ok
}

func (d *Document) toViewport(r onerender.Rect) onerender.Rect {
	x, y := d.page.ScrollOffset(d.page.ScrollingElement())
	r.X, r.Y = r.X-x, r.Y-y
	return r
}
