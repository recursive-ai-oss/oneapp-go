package oneapp

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// performAction carries out an assistive technology's request on the UI
// goroutine, through the same paths a person's input takes.
func (w *Window) performAction(id a11y.NodeID, action a11y.Action, args a11y.ActionArgs) bool {
	if w.closed || w.doc == nil {
		return false
	}
	if id >= textRunBase {
		// Text can only be brought into view.
		if action != a11y.ActionScrollIntoView || id >= generatedTextBase {
			return false
		}
		n := w.doc.Ref().Node(changeset.NodeID(id - textRunBase))
		if n == nil || n.Parent() == nil {
			return false
		}
		w.doc.Page().ScrollIntoView(w.doc.PageID(n.Parent().ID()))
		w.doc.MarkDirty()
		w.invalid = true
		return true
	}
	if id >= findNodeBase {
		defer func() { w.invalid = true }()
		return w.findAction(id, action, args)
	}
	if id >= scrollPartBase {
		part := onerender.NodeID(id - scrollPartBase)
		if action != a11y.ActionPress || !w.doc.Page().PerformScrollControl(part) {
			return false
		}
		w.doc.MarkDirty()
		return true
	}
	cid := changeset.NodeID(id)
	p, pid := w.doc.Page(), w.doc.PageID(cid)
	// A selection or a focus change paints nothing on some elements; the tree
	// still has to be read again.
	defer func() { w.invalid = true }()
	switch action {
	case a11y.ActionScrollIntoView:
		if w.doc.Ref().Node(cid) == nil {
			return false
		}
		p.ScrollIntoView(pid)
		w.doc.MarkDirty()
		return true
	case a11y.ActionFocus:
		p.Focus(pid, onerender.FocusOptions{})
		return true
	case a11y.ActionPress:
		return w.press(cid)
	case a11y.ActionExpand, a11y.ActionCollapse:
		n := w.doc.Ref().Node(cid)
		if n == nil {
			return false
		}
		open := w.expanded(n, w.doc.Ref().States(n).Expanded) == dom.True
		return open == (action == a11y.ActionExpand) || w.press(cid)
	case a11y.ActionIncrement, a11y.ActionDecrement:
		// The control's own key handling decides what a step is.
		p.Focus(pid, onerender.FocusOptions{})
		key := keys.KeyArrowUp
		if action == a11y.ActionDecrement {
			key = keys.KeyArrowDown
		}
		j := w.injector()
		j.Key(w.plat, key, true)
		j.Key(w.plat, key, false)
		return true
	case a11y.ActionSetValue:
		if n := w.doc.Ref().Node(cid); n != nil && nativeNumber(n) && args.HasNumber {
			return w.setNumber(n, pid, args.Number)
		}
		return w.typeValue(cid, args.Text)
	case a11y.ActionSetSelection:
		st, ok := p.State(pid)
		if !ok {
			return p.EditingHost(pid) == pid && w.selectInHost(pid, min(args.Start, args.End), max(args.Start, args.End))
		}
		from, to := min(args.Start, args.End), max(args.Start, args.End)
		p.SetSelectionRange(pid, unitOffset(st.Value, from), unitOffset(st.Value, to), false)
		return true
	}
	return false
}

// press clicks the element where a person would. One that cannot be brought
// into view, or that something covers, is clicked as element.click() does.
func (w *Window) press(id changeset.NodeID) bool {
	n := w.doc.Ref().Node(id)
	if n == nil {
		return false
	}
	p, pid := w.doc.Page(), w.doc.PageID(id)
	if r, ok := w.doc.BoundingClientRect(id); ok && !w.hittable(n, r) {
		p.ScrollIntoView(pid)
		w.doc.MarkDirty()
		p.Layout()
	}
	if r, ok := w.doc.BoundingClientRect(id); ok && r.W > 0 && r.H > 0 && w.hittable(n, r) {
		x, y := w.hitCentre(r)
		w.click(x, y)
	} else {
		p.Activate(pid)
		w.doc.MarkDirty()
	}
	return true
}

// typeValue replaces a text field's content the way typing does, so the page
// hears input events.
func (w *Window) typeValue(cid changeset.NodeID, text string) bool {
	p, pid := w.doc.Page(), w.doc.PageID(cid)
	st, field := p.State(pid)
	if !field && p.EditingHost(pid) != pid {
		return false
	}
	if !field {
		old, ok := w.doc.LiveText(cid)
		return ok && w.typeInHost(pid, old, text)
	}
	p.Focus(pid, onerender.FocusOptions{})
	p.SetSelectionRange(pid, 0, utf16Len(st.Value), false)
	if text != "" {
		p.InsertText(text)
	} else {
		j := w.injector()
		j.Key(w.plat, keys.KeyBackspace, true)
		j.Key(w.plat, keys.KeyBackspace, false)
	}
	w.doc.MarkDirty()
	return true
}

// setNumber gives a range or number control the value, clamped by the control,
// with the events a person's change of it raises.
func (w *Window) setNumber(n *dom.Node, pid onerender.NodeID, v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if strings.ToLower(n.Attributes()["type"]) == "number" {
		return w.typeValue(n.ID(), text)
	}
	p := w.doc.Page()
	p.Focus(pid, onerender.FocusOptions{})
	before, _ := p.State(pid)
	p.SetValue(pid, text)
	if after, _ := p.State(pid); after.Value != before.Value {
		w.doc.Dispatch(pid, &onerender.Event{Type: "input", Bubbles: true})
		w.doc.Dispatch(pid, &onerender.Event{Type: "change", Bubbles: true})
	}
	w.doc.MarkDirty()
	return true
}

// unitOffset turns a character offset of s into a UTF-16 one, clamped to s.
func unitOffset(s string, chars int) int {
	n := 0
	for _, r := range s {
		if chars <= 0 {
			break
		}
		chars--
		n += utf16.RuneLen(r)
	}
	return n
}

// charOffset is the number of characters before the UTF-16 offset units of s.
func charOffset(s string, units int) int {
	n := 0
	for _, r := range s {
		if units <= 0 {
			break
		}
		units -= utf16.RuneLen(r)
		n++
	}
	return n
}
