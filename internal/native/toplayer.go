package native

import (
	"fmt"
	"strconv"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// editAttribute applies an attribute change the page asks for as part of one of
// its own default actions: a dialog closing on Escape loses its open attribute,
// an invoker button opens one. The page edits no document itself, so the change
// is made here, in the onehtml document and in the reference document that
// answers selector queries.
func (d *Document) editAttribute(e onerender.AttributeEdit) {
	id := d.NodeOf(e.Node)
	idx, ok := d.byID[id]
	if !ok {
		return
	}
	n := d.doc.NodeAt(idx)
	if !valid(n) {
		return
	}
	ed := d.current().Edit()
	var err error
	change := changeset.NewSetAttribute(id, e.Name, e.Value)
	if e.Remove {
		err = ed.RemoveAttribute(n, e.Name)
		change = changeset.NewRemoveAttribute(id, e.Name)
	} else {
		err = ed.SetAttribute(n, e.Name, e.Value)
	}
	if err != nil {
		d.report(err)
		return
	}
	res := ed.Commit()
	if res == nil || res.New == nil {
		return
	}
	d.doc = res.New
	if d.observer != nil {
		d.observer([]changeset.Change{change})
	}
	if !res.Empty() {
		d.defer_++
		_, err := d.page.Update(res.New, res)
		d.defer_--
		d.report(err)
	}
	d.report(d.applyRef(changeset.ChangeSet{Version: changeset.Version, Changes: []changeset.Change{change}}))
	d.dirty = true
}

func (d *Document) report(err error) {
	if err != nil && d.opts.OnError != nil {
		d.opts.OnError(err)
	}
}

// applyRef applies a change set to the reference document, which counts its
// own commits: the page's attribute changes are commits the component context
// never made.
func (d *Document) applyRef(cs changeset.ChangeSet) error {
	cs.Sequence = d.refSeq + 1
	if cs.Version >= 1 && cs.Version <= changeset.VersionTopLayer {
		d.refSeq++
	}
	return d.ref.Apply(cs)
}

// element runs fn on the page node of n, holding back the change sets that the
// events fn raises produce until it returns.
func (d *Document) element(n changeset.NodeID, fn func(onerender.NodeID) error) error {
	id := d.PageID(n)
	if id == onerender.NoNode {
		return fmt.Errorf("%w: node %d does not exist", changeset.ErrChangeSet, n)
	}
	var err error
	if e2 := d.Guard(func() { err = fn(id) }); err == nil {
		err = e2
	}
	d.dirty = true
	return err
}

// ShowModal shows the dialog element n as a modal dialog, as the DOM's
// showModal() does: beforetoggle may refuse it, the rest of the page becomes
// inert and focus moves inside. It is an error for another element, or for a
// dialog that is modal already. Call it on the UI goroutine.
func (d *Document) ShowModal(n changeset.NodeID) error {
	return d.element(n, d.page.ShowModal)
}

// ShowDialog shows the dialog element n without making it modal, as the DOM's
// show() does. Call it on the UI goroutine.
func (d *Document) ShowDialog(n changeset.NodeID) error {
	return d.element(n, d.page.ShowDialog)
}

// CloseDialog closes the dialog element n as the DOM's close() does, setting
// its return value when returnValue is given. A dialog that is not open is left
// alone. The close and toggle events follow on the next frame. Call it on the
// UI goroutine.
func (d *Document) CloseDialog(n changeset.NodeID, returnValue ...string) error {
	return d.element(n, func(id onerender.NodeID) error {
		if len(returnValue) > 0 {
			return d.page.CloseDialogWith(id, returnValue[0])
		}
		return d.page.CloseDialog(id)
	})
}

// ReturnValue is the return value of the dialog element n: the one it was last
// closed with, or "".
func (d *Document) ReturnValue(n changeset.NodeID) string {
	return d.page.DialogReturnValue(d.PageID(n))
}

// ShowPopover shows the element n, which has a popover attribute. It is an
// error when it is showing already. Call it on the UI goroutine.
func (d *Document) ShowPopover(n changeset.NodeID) error {
	return d.element(n, d.page.ShowPopover)
}

// HidePopover hides the popover n. It is an error when it is not showing. Call
// it on the UI goroutine.
func (d *Document) HidePopover(n changeset.NodeID) error {
	return d.element(n, d.page.HidePopover)
}

// applyRefRun gives the reference document the changes of cs from index from
// up to the next dialog, popover or fullscreen command. The page carries those
// out, and may refuse; the reference document hears of them only through the
// attributes the page then edits (see editAttribute), between the changes
// before and after.
func (d *Document) applyRefRun(cs changeset.ChangeSet, from int) error {
	to := from
	for to < len(cs.Changes) && !isTopLayer(cs.Changes[to]) {
		to++
	}
	cs.Changes = cs.Changes[from:to]
	return d.applyRef(cs)
}

func isTopLayer(c changeset.Change) bool {
	switch c.Kind {
	case changeset.ShowModal, changeset.ShowDialog, changeset.CloseDialog, changeset.ShowPopover,
		changeset.HidePopover, changeset.TogglePopover, changeset.RequestFullscreen, changeset.ExitFullscreen:
		return true
	}
	return false
}

// FullscreenHost shows one element on the whole screen for a document, which
// has no window of its own. Its methods run on the UI goroutine. The host
// fires fullscreenchange or fullscreenerror once it knows the outcome.
type FullscreenHost interface {
	RequestFullscreen(n changeset.NodeID)
	ExitFullscreen()
	// FullscreenElement is the element that is fullscreen now, or 0.
	FullscreenElement() changeset.NodeID
}

// SetFullscreenHost sets what carries out requestFullscreen; without one (the
// default) a request fires fullscreenerror.
func (d *Document) SetFullscreenHost(h FullscreenHost) { d.fs = h }

// topLayer carries out one dialog, popover or fullscreen command (HTML, the
// dialog element and the popover attribute; Fullscreen API). A command that
// would change nothing is left out, and one the page refuses is reported
// without stopping the rest of its set.
func (d *Document) topLayer(c changeset.Change) {
	d.defer_++
	defer func() { d.defer_--; d.dirty = true }()
	if c.Kind == changeset.ExitFullscreen {
		if d.fs != nil {
			d.fs.ExitFullscreen()
		}
		return
	}
	p := d.PageID(c.Node)
	s, ok := d.elementState(c.Node)
	if p == onerender.NoNode || !ok {
		return
	}
	var err error
	switch c.Kind {
	case changeset.ShowModal:
		if !s.Modal {
			err = d.page.ShowModal(p)
		}
	case changeset.ShowDialog:
		err = d.page.ShowDialog(p)
	case changeset.CloseDialog:
		if c.ValueKind == changeset.ValueText {
			err = d.page.CloseDialogWith(p, c.Value)
		} else {
			err = d.page.CloseDialog(p)
		}
	case changeset.ShowPopover, changeset.HidePopover, changeset.TogglePopover:
		open := !s.PopoverOpen
		switch {
		case c.Kind == changeset.ShowPopover:
			open = true
		case c.Kind == changeset.HidePopover:
			open = false
		case c.Value != "":
			open, err = strconv.ParseBool(c.Value)
		}
		if err != nil || open == s.PopoverOpen {
			break
		}
		if open {
			err = d.page.ShowPopover(p)
		} else {
			err = d.page.HidePopover(p)
		}
	case changeset.RequestFullscreen:
		if d.fs != nil {
			d.fs.RequestFullscreen(c.Node)
		} else {
			d.page.DispatchEvent(p, &onerender.Event{Type: "fullscreenerror", Bubbles: true, Composed: true, Trusted: true})
		}
	}
	if err != nil {
		d.report(fmt.Errorf("oneapp: %s on node %d: %w", c.Kind, c.Node, err))
	}
}

// settle applies the sets that are waiting for an event to return. A handler
// that calls a method and then reads what it did must see it, as in a browser,
// so the reads below apply them first; the events that raises are dispatched
// inside the handler, as showPopover's beforetoggle is.
func (d *Document) settle() {
	for len(d.queue) > 0 {
		cs := d.queue[0]
		d.queue = d.queue[1:]
		d.report(d.applyNow(cs))
	}
}

// ElementState implements [changeset.ElementStates] with what the page shows,
// which makes the component methods for dialogs, popovers and fullscreen
// report the errors HTML lists.
func (d *Document) ElementState(n changeset.NodeID) (changeset.ElementState, bool) {
	d.settle()
	return d.elementState(n)
}

func (d *Document) elementState(n changeset.NodeID) (changeset.ElementState, bool) {
	s, ok := d.ref.ElementState(n)
	if !ok {
		return s, false
	}
	s.Modal, s.PopoverOpen, s.ReturnValue = false, false, ""
	s.Fullscreen = d.fs != nil && d.fs.FullscreenElement() == n
	if p := d.PageID(n); p != onerender.NoNode {
		top := d.page.InTopLayer(p)
		s.Modal = top && s.IsDialog && s.DialogOpen
		s.PopoverOpen = top && s.Popover != "" && !s.DialogOpen
		s.ReturnValue = d.page.DialogReturnValue(p)
	}
	return s, true
}

var _ changeset.ElementStates = (*Document)(nil)
