package native

import (
	"fmt"
	"image"
	"recursiveai.org/go/oneapp/internal/canvashook"
	"slices"
	"strings"

	"recursiveai.org/go/oneapp/canvas"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// ErrNotCanvas reports that there is no canvas element where one was asked for.
var ErrNotCanvas = canvas.ErrNotCanvas

// pageCanvas is the drawing context of one canvas element.
type pageCanvas struct {
	ctx          *canvas.Context
	attrW, attrH int // the size the element last gave
	changed      bool
	shown        *image.NRGBA     // the bitmap the page holds
	shownAt      onerender.NodeID // and the element it was given to
}

// Canvas returns the 2D drawing context of the first canvas element matching
// selector. Every call for one element returns the same context, which keeps the settings the first call gave. The bitmap has
// the size of the element's width and height attributes, 300 by 150 without
// them; changing either attribute, or calling the context's Resize, clears it.
// Text is drawn with the page's fonts. Use it on the goroutine that runs the
// page.
func (d *Document) Canvas(selector string, opts ...canvas.Option) (*canvas.Context, error) {
	id, ok := d.Find(selector)
	if !ok {
		return nil, fmt.Errorf("%w: nothing matches %q", ErrNotCanvas, selector)
	}
	return d.CanvasNode(id, opts...)
}

// CanvasNode is Canvas for an element known by its id in the page.
func (d *Document) CanvasNode(id changeset.NodeID, opts ...canvas.Option) (*canvas.Context, error) {
	if c, ok := d.canvases[id]; ok && d.ref.Node(id) != nil {
		return c.ctx, nil
	}
	n := d.ref.Node(id)
	if n == nil || !strings.EqualFold(n.Tag(), "canvas") {
		return nil, fmt.Errorf("%w: node %d", ErrNotCanvas, id)
	}
	c := &pageCanvas{}
	c.attrW, c.attrH = d.canvasSize(id)
	c.ctx = canvas.New(c.attrW, c.attrH, append(slices.Clip(opts),
		canvashook.Option(canvashook.Host{Fonts: d.opts.Page.Fonts,
			Sync:    func() { d.syncCanvas(id, c) },
			Changed: func() { c.changed, d.dirty = true, true },
			Resized: func(w, h int) {
				if aw, ah := d.canvasSize(id); aw != w || ah != h {
					// An error means the element has gone; the bitmap still has
					// its new size.
					_ = d.SetAttribute(id, "width", fmt.Sprint(w))
					_ = d.SetAttribute(id, "height", fmt.Sprint(h))
				}
			}}).(canvas.Option))...)
	if d.canvases == nil {
		d.canvases = map[changeset.NodeID]*pageCanvas{}
	}
	d.canvases[id] = c
	return c.ctx, nil
}

// canvasSize reads the bitmap size the element asks for (HTML Standard section
// 4.12.5: non-negative integers, else 300 by 150).
func (d *Document) canvasSize(id changeset.NodeID) (w, h int) {
	w, h = 300, 150
	if n := d.ref.Node(id); n != nil {
		attrs := n.Attributes()
		if v, ok := dimension(attrs["width"]); ok {
			w = v
		}
		if v, ok := dimension(attrs["height"]); ok {
			h = v
		}
	}
	return w, h
}

// dimension follows the rules for parsing non-negative integers: leading space
// and a plus sign are allowed, and what follows the digits is ignored.
func dimension(s string) (int, bool) {
	s = strings.TrimPrefix(strings.TrimLeft(s, " \t\n\f\r"), "+")
	n, i := 0, 0
	for ; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		n = min(n*10+int(s[i]-'0'), 1<<30)
	}
	return n, i > 0
}

// syncCanvas clears the bitmap when the element's size attributes changed.
func (d *Document) syncCanvas(id changeset.NodeID, c *pageCanvas) {
	if d.ref.Node(id) == nil {
		return
	}
	w, h := d.canvasSize(id)
	if w == c.attrW && h == c.attrH {
		return
	}
	c.attrW, c.attrH = w, h
	if img := canvashook.Bitmap(c.ctx); img.Rect.Dx() != w || img.Rect.Dy() != h {
		c.ctx.Resize(w, h)
	}
}

// flushCanvases brings the page up to date with its canvases before a paint.
func (d *Document) flushCanvases() {
	for id, c := range d.canvases {
		if d.ref.Node(id) == nil {
			delete(d.canvases, id)
			continue
		}
		d.syncCanvas(id, c)
		// An element that is not in the page yet keeps its change for later.
		if p := d.PageID(id); c.changed && p != onerender.NoNode {
			c.changed = false
			d.showCanvas(p, c)
		}
	}
}

// showCanvas hands an element's bitmap to the page, which shows it as the
// element's content. The page copies the pixels when it next needs them.
func (d *Document) showCanvas(p onerender.NodeID, c *pageCanvas) {
	img := canvashook.Bitmap(c.ctx)
	switch {
	case img.Rect.Empty():
		d.page.ClearCanvasImage(p)
		c.shown = nil
	case img == c.shown && p == c.shownAt && d.page.InvalidateCanvas(p):
	default:
		c.shown, c.shownAt = nil, p
		if d.page.SetCanvasImage(p, onerender.ImageInfo{Pixels: img}) {
			c.shown = img
		}
	}
}
