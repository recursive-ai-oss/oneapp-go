package oneapp

// The text of a page that no element's name carries: the words in a div, a
// span or around a link. Core-AAM 1.2 and HTML-AAM give generic elements no
// object of their own; their text is read as static text, in reading order.
// It is taken from the page's styled tree, which has what is shown: live text,
// generated content and the computed display and visibility.

import (
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// The ids of text runs: the change-set id of a run's first text node, or the
// page's id of a generated one, kept apart from each other and from all else.
const (
	textRunBase       = 1 << 43
	generatedTextBase = 1 << 44
)

const maxTextDepth = 512

// textUse is what becomes of the text directly inside a node.
type textUse uint8

const (
	textRead    textUse = iota // static text children
	textOwn                    // the node's own text: a leaf heading or paragraph
	textCovered                // said by the node's name or value already
)

// textRun is adjacent text, read as one.
type textRun struct {
	first    onerender.NodeID
	parent   onerender.NodeID // the element of the first text
	texts    []onerender.NodeID
	text     string
	preserve bool
	covered  bool
	id       a11y.NodeID // once it has a node
}

// cover is the smallest rectangle holding both; an empty one adds nothing.
func cover(a, b a11y.Rect) a11y.Rect {
	if a.Width <= 0 && a.Height <= 0 {
		return b
	}
	if b.Width <= 0 && b.Height <= 0 {
		return a
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return a11y.Rect{X: x, Y: y, Width: max(a.X+a.Width, b.X+b.Width) - x, Height: max(a.Y+a.Height, b.Y+b.Height) - y}
}

// veiled reports whether an element's computed visibility keeps it from being
// seen. What it holds may still be shown.
func (w *Window) veiled(cid changeset.NodeID) bool {
	p := w.doc.Page()
	st := p.Tree().Style(w.doc.PageID(cid))
	return st != nil && st.Visible != onerender.VisibilityVisible
}

// styledAway reports whether an element and all in it are kept from being
// shown: display none on it or around it, or inert.
func (w *Window) styledAway(cid changeset.NodeID) bool {
	p := w.doc.Page()
	id := w.doc.PageID(cid)
	if id == onerender.NoNode {
		return false
	}
	t := p.Tree()
	for a, i := id, 0; a != onerender.NoNode && i < maxTextDepth; a, i = t.Parent(a), i+1 {
		if st := t.Style(a); st != nil && st.Display == onerender.DisplayNone {
			return true
		}
	}
	return p.Inert(id)
}
