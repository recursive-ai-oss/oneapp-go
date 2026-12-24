package oneapp

// The caret, the selection and the changes of text in an editing host, whose
// content is a tree of the page's nodes rather than a control's value.

import (
	"unicode/utf8"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

// hostText calls f with each text node under n in document order until f
// returns false; before is called for every node as it is reached.
func hostText(n onehtml.Node, before func(onehtml.Node) bool, f func(onehtml.Node) bool) bool {
	if !before(n) {
		return false
	}
	if n.Kind() == onehtml.TextNode {
		return f(n)
	}
	for c := n.FirstChild(); c.Valid(); c = c.NextSibling() {
		if !hostText(c, before, f) {
			return false
		}
	}
	return true
}

// hostOffset is the number of characters of the host's text before a position
// of the page's selection; false for a position outside the host.
func (w *Window) hostOffset(host onehtml.Node, pos onerender.TextPosition) (int, bool) {
	at := w.doc.Page().DOMNode(pos.Node)
	if !at.Valid() {
		return 0, false
	}
	// A position in an element is a child index: it stands before that child,
	// or at the element's end.
	var stop, end onehtml.Node
	if at.Kind() != onehtml.TextNode {
		c := at.FirstChild()
		for i := 0; i < pos.Offset && c.Valid(); i++ {
			c = c.NextSibling()
		}
		stop = c
		if !c.Valid() {
			for p := at; p.Valid() && p != host && !end.Valid(); p = p.Parent() {
				end = p.NextSibling()
			}
			stop = end
		}
	}
	chars, found, inside := 0, false, false
	hostText(host, func(n onehtml.Node) bool {
		inside = inside || n == at
		if stop.Valid() && n == stop {
			found = true
		}
		return !found
	}, func(n onehtml.Node) bool {
		if n == at {
			chars += charOffset(n.Data(), pos.Offset)
			found = true
			return false
		}
		chars += utf8.RuneCountInString(n.Data())
		return true
	})
	return chars, found || inside && at.Kind() != onehtml.TextNode
}

// hostSelection is the selected range of an editing host in characters; false
// when the page's selection is not in it.
func (w *Window) hostSelection(pid onerender.NodeID) (start, end int, ok bool) {
	p := w.doc.Page()
	anchor, focus, has := p.Selection()
	host := p.DOMNode(pid)
	if !has || !host.Valid() {
		return 0, 0, false
	}
	a, okA := w.hostOffset(host, anchor)
	f, okF := w.hostOffset(host, focus)
	return min(a, f), max(a, f), okA && okF
}

// hostPosition is the place in the page's text after chars characters of the
// host, clamped to its text.
func (w *Window) hostPosition(pid onerender.NodeID, chars int) (onerender.TextPosition, bool) {
	p := w.doc.Page()
	var pos onerender.TextPosition
	found := false
	hostText(p.DOMNode(pid), func(onehtml.Node) bool { return true }, func(n onehtml.Node) bool {
		data := n.Data()
		l := utf8.RuneCountInString(data)
		pos, found = onerender.TextPosition{Node: p.NodeOf(n), Offset: utf16Len(data)}, true
		if chars <= l {
			pos.Offset = unitOffset(data, chars)
			return false
		}
		chars -= l
		return true
	})
	return pos, found
}

// selectInHost selects characters start to end of an editing host, which takes
// the focus as a press on it would.
func (w *Window) selectInHost(pid onerender.NodeID, start, end int) bool {
	p := w.doc.Page()
	p.Focus(pid, onerender.FocusOptions{})
	a, okA := w.hostPosition(pid, max(start, 0))
	f, okF := w.hostPosition(pid, max(end, 0))
	if !okA || !okF || !p.SetSelection(a, f) {
		return false
	}
	w.doc.MarkDirty()
	return true
}

// typeInHost makes an editing host's text read text by typing over the part
// that differs, so that the formatting around it stays.
func (w *Window) typeInHost(cid onerender.NodeID, old, text string) bool {
	offset, removed, added := textChange(old, text)
	if removed == "" && added == "" {
		return true
	}
	p := w.doc.Page()
	if old == "" {
		p.Focus(cid, onerender.FocusOptions{})
		p.ExecCommand("selectAll", "")
	} else if !w.selectInHost(cid, offset, offset+utf8.RuneCountInString(removed)) {
		return false
	}
	if added != "" {
		p.InsertText(added)
	} else {
		j := w.injector()
		j.Key(w.plat, keys.KeyBackspace, true)
		j.Key(w.plat, keys.KeyBackspace, false)
	}
	w.doc.MarkDirty()
	return true
}
