package kit

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// restoreFocus returns focus to node n when it is still in the document.
func restoreFocus(ctx *oneui.Context, n oneui.NodeID) {
	if n == 0 {
		return
	}
	if in, err := ctx.Contains(oneui.Root, n); err != nil || !in {
		return
	}
	ctx.Focus(n)
}

// focusEntry moves focus into a layer that has just opened. A host may apply
// the change set of an event only after the event returns; the layer's
// controls cannot be asked for until then, so the layer itself takes the focus
// and its focus event, which arrives once the controls exist, moves it on.
type focusEntry struct{ pending bool }

func (f *focusEntry) enter(layer *oneui.ElementRef) {
	if ok, _ := layer.FocusFirstTabbable(); ok {
		f.pending = false
		return
	}
	f.pending = true
	_ = layer.Focus()
}

func (f *focusEntry) focused(layer *oneui.ElementRef, e *oneui.Event) {
	if f.pending && e.Target == layer.Node() {
		f.pending = false
		_, _ = layer.FocusFirstTabbable()
	}
}

// returnFocus gives focus back to the opener when a closing layer holds it.
func returnFocus(ctx *oneui.Context, layer *oneui.ElementRef, opener oneui.NodeID) {
	if opener == 0 || layer.Node() == 0 {
		return
	}
	if cur, _ := ctx.ActiveElement(); cur != 0 {
		if in, err := layer.Contains(cur); err == nil && in {
			restoreFocus(ctx, opener)
		}
	}
}

// trapTab keeps Tab and Shift+Tab inside root: from the last control it wraps
// to the first and back, using the document's own tab order, so disabled,
// hidden and inert controls are skipped (WAI-ARIA Authoring Practices, modal
// dialog). When the tab order is empty the key is swallowed.
func trapTab(ctx *oneui.Context, root *oneui.ElementRef, e *oneui.Event) {
	list, err := root.Tabbable()
	if err != nil {
		return
	}
	e.PreventDefault()
	if len(list) == 0 {
		return
	}
	cur, _ := ctx.ActiveElement()
	at := -1
	for i, n := range list {
		if n == cur {
			at = i
			break
		}
	}
	back := e.Modifiers&changeset.ModShift != 0
	var to int
	switch {
	case at < 0 && back:
		to = len(list) - 1
	case at < 0:
		to = 0
	case back:
		to = (at - 1 + len(list)) % len(list)
	default:
		to = (at + 1) % len(list)
	}
	ctx.Focus(list[to])
}

// commandModifiers are the keys that make a shortcut: Ctrl, or Meta on a Mac.
const commandModifiers = changeset.ModControl | changeset.ModMeta

// setState sets a field the template reads and renders the component again
// when the value changed.
func setState[T comparable](b *oneui.Base, field *T, v T) {
	if *field != v {
		*field = v
		b.InvalidateAll()
	}
}
