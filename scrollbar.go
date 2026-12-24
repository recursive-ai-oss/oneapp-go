package oneapp

import (
	"math"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/onerender"
)

// Classic scroll bars: the page draws them, the host works them. A press on a
// bar scrolls its box and never reaches the page, so it starts no selection
// (CSS Overflow 3, scrolling mechanisms).

const (
	barWidth     = 15.0
	thinBarWidth = 10.0
	barLine      = 40.0  // an arrow button's step, CSS px
	barPage      = 0.875 // the part of the box a press on the track moves
)

// scrollBar is one bar of a scrolling box, in viewport CSS px.
type scrollBar struct {
	node              onerender.NodeID
	vertical          bool
	x, y, length      float64
	thick             float64
	client, span, max float64
}

// thumbDrag is a bar's thumb being dragged.
type thumbDrag struct {
	bar   scrollBar
	at    float64 // the pointer's position along the bar at the press
	start float64 // the scroll offset at the press
}

func (b scrollBar) along(x, y float64) float64 {
	if b.vertical {
		return y - b.y
	}
	return x - b.x
}

// thumb returns where the thumb lies along the bar, as the page draws it, and
// the room it can travel.
func (b scrollBar) thumb(offset float64) (from, size, travel float64) {
	inset, least := b.thick+3, 17.0
	if b.thick < barWidth {
		inset, least = b.thick+2, 11
	}
	track := b.length - 2*inset
	if track <= 0 || b.span <= b.client {
		return inset, 0, 0
	}
	size = min(max(math.Floor(track*b.client/b.span+0.5), least), track)
	travel = track - size
	if b.max > 0 {
		from = inset + travel*min(max(offset/b.max, 0), 1)
	}
	return from, size, travel
}

// barAt finds the bar under a point of the viewport.
func (w *Window) barAt(x, y float64) (scrollBar, bool) {
	p := w.doc.Page()
	if !p.IsOverScrollbar(x, y) {
		return scrollBar{}, false
	}
	root := p.ScrollingElement()
	for _, node := range []onerender.NodeID{root, p.ElementFromPoint(x, y)} {
		m, ok := p.ScrollMetrics(node)
		if !ok {
			continue
		}
		var ox, oy float64
		if node != root {
			n := w.domNode(node)
			e, has := p.ElementMetrics(node)
			if n == nil || !has {
				continue
			}
			r, has := w.doc.BoundingClientRect(n.ID())
			if !has {
				continue
			}
			ox, oy = r.X+float64(e.ClientLeft), r.Y+float64(e.ClientTop)
		}
		thick := barWidth
		if v, _ := p.ResolvedValue(node, "", "scrollbar-width"); v == "thin" {
			thick = thinBarWidth
		}
		cw, ch := float64(m.ClientWidth), float64(m.ClientHeight)
		if m.VerticalBar && x >= ox+cw && x < ox+cw+thick && y >= oy && y < oy+ch {
			return scrollBar{node, true, ox + cw, oy, ch, thick, ch, float64(m.ScrollHeight), m.MaxScrollTop}, true
		}
		if m.HorizontalBar && y >= oy+ch && y < oy+ch+thick && x >= ox && x < ox+cw {
			return scrollBar{node, false, ox, oy + ch, cw, thick, cw, float64(m.ScrollWidth), m.MaxScrollLeft}, true
		}
	}
	return scrollBar{}, false
}

func (w *Window) scrollBarBy(b scrollBar, d float64) {
	_ = w.doc.Guard(func() {
		if b.vertical {
			w.doc.Page().ScrollBy(b.node, 0, d)
		} else {
			w.doc.Page().ScrollBy(b.node, d, 0)
		}
	})
	w.repaint()
}

// scrollBarInput works the bars with the mouse and reports whether it used the event.
func (w *Window) scrollBarInput(ev event.Event) bool {
	switch e := ev.(type) {
	case event.PointerButton:
		if e.Pointer != event.PointerMouse || e.Button != event.ButtonLeft {
			return false
		}
		if !e.Down {
			used := w.text.barHeld
			w.text.barHeld, w.text.drag = false, nil
			return used
		}
		x, y := float64(e.X), float64(e.Y)
		b, ok := w.barAt(x, y)
		if !ok {
			return false
		}
		w.text.barHeld = true
		sx, sy := w.doc.Page().ScrollOffset(b.node)
		offset := sx
		if b.vertical {
			offset = sy
		}
		at := b.along(x, y)
		from, size, _ := b.thumb(offset)
		switch {
		case at < b.thick:
			w.scrollBarBy(b, -barLine)
		case at >= b.length-b.thick:
			w.scrollBarBy(b, barLine)
		case at < from:
			w.scrollBarBy(b, -b.client*barPage)
		case at >= from+size:
			w.scrollBarBy(b, b.client*barPage)
		default:
			w.text.drag = &thumbDrag{b, at, offset}
		}
		return true
	case event.PointerMove:
		d := w.text.drag
		if d == nil {
			return w.text.barHeld
		}
		_, _, travel := d.bar.thumb(d.start)
		if travel > 0 {
			want := d.start + (d.bar.along(float64(e.X), float64(e.Y))-d.at)*d.bar.max/travel
			sx, sy := w.doc.Page().ScrollOffset(d.bar.node)
			now := sx
			if d.bar.vertical {
				now = sy
			}
			w.scrollBarBy(d.bar, min(max(want, 0), d.bar.max)-now)
		}
		return true
	}
	return false
}
