package canvas

import (
	"errors"
	"fmt"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ErrNotCanvas reports that there is no canvas element where one was asked for.
var ErrNotCanvas = errors.New("canvas: not a canvas element")

// nodeHost is a component host that keeps the bitmaps itself.
type nodeHost interface {
	CanvasNode(changeset.NodeID, ...Option) (*Context, error)
}

// Of returns the context of the canvas element a component bound to ref, in a
// window or in a browser: with ref="{Surface}" in the template,
//
//	g, err := canvas.Of(c.Context(), &c.Surface)
//
// Draw from the component's OnMounted or later, on the UI goroutine. Every call
// for one element returns the same context. In a browser the context draws on
// the element's own 2D context, with the browser's fonts.
func Of(ctx *oneui.Context, ref *oneui.ElementRef, opts ...Option) (*Context, error) {
	if ctx == nil || ref == nil || !ref.IsBound() {
		return nil, fmt.Errorf("%w: the reference is not bound", ErrNotCanvas)
	}
	h := ctx.ElementProxies()
	if n, ok := h.(nodeHost); ok {
		return n.CanvasNode(ref.Node(), opts...)
	}
	return elementOf(h, ref.Node(), opts)
}
