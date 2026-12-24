// Package canvashook is what a host of canvases needs of package canvas beyond
// its public API.
package canvashook

import (
	"image"

	"recursiveai.org/go/onerender"
)

// Host is what a host hooks into a context.
type Host struct {
	// Fonts draws the context's text.
	Fonts *onerender.Fonts
	// Changed is called after each operation that may have changed pixels.
	Changed func()
	// Sync is called before each operation that reads or writes the bitmap,
	// so that the host can first apply a size the document gave the canvas.
	Sync func()
	// Resized is called after Resize.
	Resized func(width, height int)
}

// Package canvas sets these.
var (
	// Option returns the canvas.Option that hooks h into a new context.
	Option func(h Host) any
	// Bitmap returns the bitmap of a *canvas.Context without calling Sync.
	Bitmap func(context any) *image.NRGBA
)
