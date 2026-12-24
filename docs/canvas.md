# Drawing on a canvas

Package `recursiveai.org/go/oneapp/canvas` is the 2D context of the HTML canvas
(HTML Standard section 4.12.5) with Go names.

In a window the element shows the bitmap, scaled to its CSS size, and repaints
when it changes.

## Getting a context

| Where | Call |
|---|---|
| A page made from HTML | `page.Canvas("#chart")` |
| A component with `ref="{Surface}"` | `canvas.Of(c.Context(), &c.Surface)` |
| A canvas element, in a browser | `canvas.Element(el)` |
| No window | `canvas.New(width, height)` |

The bitmap has the size of the element's `width` and `height` attributes (300 by
150 without them). Changing either, or calling `Resize`, clears it and resets the
state. Draw on the UI goroutine.

```go
c, err := page.Canvas("#chart")
if err != nil {
	return err
}
g := canvas.NewLinearGradient(0, 0, 0, 120)
if err := g.AddColorStop(0, color.NRGBA{37, 99, 235, 255}); err != nil {
	return err
}
if err := g.AddColorStop(1, color.NRGBA{147, 197, 253, 255}); err != nil {
	return err
}
c.SetFillStyle(g)
c.FillRect(10, 40, 24, 70)
if err := c.SetFont("12px sans-serif"); err != nil {
	return err
}
c.FillText("sales", 10, 14)
```

## What there is

- State: `Save`, `Restore`, `Reset`, transforms, global alpha, all 26 composite
  operations, `filter`, image smoothing, line width, caps, joins, miter limit,
  dashes and shadows.
- Paths: the current path and reusable `Path` values, with arcs, ellipses, curves,
  rounded rectangles and SVG path data (`ParsePath`); fill, stroke, clip and hit
  tests; `DrawFocusIfNeeded`.
- Paints: colours (`color.Color`, or CSS text through `ParseColor`), linear,
  radial and conic gradients, and patterns. Gradients and patterns are live.
- Text: `FillText`, `StrokeText`, `MeasureText`, with the font shorthand,
  alignment, baseline, direction, spacing, kerning, stretch, small capitals and
  language. Text is set by the page engine, so fallback fonts, shaping and
  right-to-left order are those of page text, and colour emoji keep their colours.
- Images and pixels: `DrawImage` and its two other forms, `ImageData`,
  `PutImageData`, `Encode` and `DataURL` as PNG, JPEG or WebP.

## In a browser

The context draws on the element's own 2D context, so the browser rasterizes and
sets the text with its fonts, and measures, pixels and data URLs are its own.
The same calls work; `WithFonts` and `Opaque` are for bitmaps of your own.

A program that only draws on the browser's canvases does not link the page
engine's text and layout code. Calling `New` or `ParseColor` there does, and adds
tens of megabytes to the WebAssembly file.

## Limits

- A bitmap has at most 32767 pixels a side and 64 million in all.
- `direction` and `lang` start as left-to-right and unset; they are not taken from
  the element.
- Fonts a page loads with `@font-face` are not used by its canvases.
