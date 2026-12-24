// Package canvas draws on a bitmap with the operations of the HTML canvas's 2D
// context: paths, fills and strokes, gradients and patterns, images, text in
// any script, shadows, filters, compositing and pixel access (HTML Standard
// section 4.12.5).
//
// A context draws into an image by itself:
//
//	c := canvas.New(200, 100)
//	c.SetFillColor(color.NRGBA{R: 255, A: 255})
//	c.FillRect(10, 10, 80, 40)
//	err := c.Encode(w, "image/png", 1)
//
// A component gets the context of its own canvas element with Of, and a page
// made from HTML with the page's Canvas method. In a browser the context draws
// on the element's own 2D context.
//
// Text is set by the page engine, so fallback fonts, shaping, bidirectional
// order and measured widths are those of the page's own text.
package canvas
