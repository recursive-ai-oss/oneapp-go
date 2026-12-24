package gpu2d

import (
	"errors"
	"fmt"

	"recursiveai.org/go/onerender"
)

var errTooBig = errors.New("gpu2d: item too large for the atlas")

// miniList builds a list that holds item i alone, drawn through the
// translation t. Rasterizing it gives the item's pixels with no other item
// and no scope around it.
func miniList(l *onerender.DisplayList, i int, it *onerender.Item, t onerender.Matrix) (*onerender.DisplayList, error) {
	m := onerender.NewDisplayList()
	id := onerender.ItemID(1)
	next := func() onerender.ItemID { id++; return id }
	if err := m.PushTransform(1, t); err != nil {
		return nil, err
	}
	var err error
	switch it.Kind {
	case onerender.ItemFillPath:
		var p onerender.Paint
		if p, err = copyPaint(m, l, it.Paint); err == nil {
			err = m.FillPath(next(), l.PathOf(i), it.Rule, p)
		}
	case onerender.ItemFillRect:
		var p onerender.Paint
		if p, err = copyPaint(m, l, it.Paint); err == nil {
			err = m.FillRect(next(), it.Rect, p)
		}
	case onerender.ItemFillRoundedRect:
		var p onerender.Paint
		if p, err = copyPaint(m, l, it.Paint); err == nil {
			err = m.FillRoundedRectBleed(next(), it.Rect, it.Radii, it.Bleed, p)
		}
	case onerender.ItemBorder:
		if b := l.BorderOf(i); b != nil {
			err = m.DrawBorder(next(), it.Rect, it.Radii, b.Sides)
		}
	case onerender.ItemBoxShadow:
		if s := l.ShadowOf(i); s != nil {
			err = m.DrawShadow(next(), it.Rect, it.Radii, *s)
		}
	case onerender.ItemSVG:
		if s := l.SVGOf(i); s != nil {
			err = m.DrawSVG(next(), it.Rect, s.Color, s.Markup)
		}
	case onerender.ItemImage:
		if d := l.ImageOf(i); d != nil {
			err = m.DrawImage(next(), *d, it.Rect)
		}
	case onerender.ItemGlyphRun:
		r := l.RunOf(i)
		if r == nil {
			break
		}
		ids, x, y, cl := l.GlyphsOf(i)
		err = m.DrawGlyphRun(next(), onerender.GlyphRunSpec{
			Face: r.Face, Size: r.Size, Origin: r.Origin, Color: r.Color,
			Glyphs: ids, X: x, Y: y, Clusters: cl, Text: r.Text, RTL: r.RTL, Blur: r.Blur,
			SynthBold: r.SynthBold, SynthSlant: r.SynthSlant, Bounds: it.Local,
		})
	default:
		return nil, fmt.Errorf("gpu2d: %v is not a leaf", it.Kind)
	}
	if err != nil {
		return nil, err
	}
	if err := m.PopTransform(); err != nil {
		return nil, err
	}
	return m, nil
}

// copyPaint copies a paint, and its gradient, from one list to another.
func copyPaint(dst, src *onerender.DisplayList, p onerender.Paint) (onerender.Paint, error) {
	if p.Kind == onerender.PaintSolid {
		return p, nil
	}
	g, stops := src.GradientOf(p.Gradient)
	if g == nil {
		return onerender.Paint{}, errors.New("gpu2d: gradient missing")
	}
	return dst.AddGradient(*g, stops)
}
