package native

import (
	"strings"

	"recursiveai.org/go/onerender"
)

// A browser shows a listener's changes to the document at once, so the default
// action of an event acts on the page as the listeners left it (DOM Standard
// section 2.9: activation behavior runs after dispatch). Here change sets made
// during a page event wait until the page call returns, which is after the
// default action. For the events the page acts on, they are applied as soon as
// the last listener of the event has run.

// afterListeners is called once a listener of e has run.
func (d *Document) afterListeners(e *onerender.Event) {
	// Nothing follows a cancelled event, and a cancelled click still needs the
	// checkbox it is about to put back.
	if e.DefaultPrevented || d.applying > 0 || len(d.queue) == 0 || !d.actsNext(e) || d.heardLater(e) {
		return
	}
	el, id := d.actionElement(e)
	checkable := el == "input" && d.checkable(id)
	_ = d.applyQueued() // OnError has heard
	// Asking for a control's state brings the page's controls up to date with
	// the edit, so an input whose type changed acts as what it is now.
	d.page.State(e.Target)
	if e.Type != "click" {
		return
	}
	// The page tests a button's disabled state before the click and not again;
	// a button its listeners disabled does nothing (HTML Standard section
	// 4.10.6). No listener is left to see the cancellation. A checkbox or
	// radio button is not cancelled: disabling one does not stop its input and
	// change events (section 4.10.5).
	switch {
	case checkable:
		// A box that became another kind of input has no input or change
		// event to fire; the page only remembers what it was.
		if d.ref.Node(d.NodeOf(id)) != nil && !d.checkable(id) {
			e.PreventDefault()
		}
	case (el == "button" || el == "input") && d.page.Disabled(id):
		e.PreventDefault()
	}
}

// actsNext reports whether the page goes on to do something of its own that
// reads the document.
func (d *Document) actsNext(e *onerender.Event) bool {
	switch e.Type {
	case "submit", "reset":
		// The entry list is made after the submit event (HTML Standard section
		// 4.10.21.3), and the controls are reset after the reset event.
		return true
	case "click":
		el, id := d.actionElement(e)
		// For a mouse click the page changes a checkbox or radio button after
		// the listeners, not before them: a checkedness they set has to be
		// applied after that, or the page would toggle it again.
		if el == "input" && e.Trusted && d.checkable(id) && d.queueSetsChecked() {
			return false
		}
		return el != ""
	case "keydown":
		return e.Key == "Enter" || e.Key == " "
	case "keyup":
		return e.Key == " "
	case "beforeinput":
		// Enter in a field submits its form (section 4.10.21.2).
		return e.InputType == "insertLineBreak"
	case "change":
		return d.entering
	}
	return false
}

// actionElement returns the tag and page id of the nearest element on the
// event's path that may have activation behavior, or "".
func (d *Document) actionElement(e *onerender.Event) (string, onerender.NodeID) {
	for _, p := range e.Path {
		n := d.ref.Node(d.NodeOf(p))
		if n == nil {
			continue
		}
		switch tag := n.Tag(); tag {
		case "a", "area", "button", "input", "label", "summary":
			return tag, p
		}
	}
	return "", onerender.NoNode
}

func (d *Document) checkable(p onerender.NodeID) bool {
	n := d.ref.Node(d.NodeOf(p))
	if n == nil {
		return false
	}
	t := n.Attributes()["type"]
	return strings.EqualFold(t, "checkbox") || strings.EqualFold(t, "radio")
}

func (d *Document) queueSetsChecked() bool {
	for _, cs := range d.queue {
		for _, c := range cs.Changes {
			if c.Name == "checked" || c.Name == "indeterminate" {
				return true
			}
		}
	}
	return false
}

// heardLater reports whether a node further along the event's path has a
// listener that is still to run. Applying waits for it, so that every listener
// of one event sees the same tree.
func (d *Document) heardLater(e *onerender.Event) bool {
	if !e.Bubbles || e.PropagationStopped() {
		return false
	}
	after := false
	for _, p := range e.Path {
		if after {
			id := d.NodeOf(p)
			if _, ok := d.listeners[id][e.Type]; ok || d.hosted[id][e.Type] > 0 {
				return true
			}
		}
		after = after || p == e.CurrentTarget
	}
	return false
}

// applyQueued applies the change sets queued so far. Events that applying one
// raises queue theirs behind it.
func (d *Document) applyQueued() (first error) {
	for len(d.queue) > 0 {
		cs := d.queue[0]
		d.queue = d.queue[1:]
		if err := d.applyNow(cs); err != nil {
			if first == nil {
				first = err
			}
			if d.opts.OnError != nil {
				d.opts.OnError(err)
			}
		}
	}
	return first
}
