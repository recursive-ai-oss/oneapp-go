package native

import (
	"fmt"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// This file is the small editing surface for pages made from HTML, where no
// component owns the nodes: find an element, listen to it, change its text,
// attributes and classes. Pages that mount components should write through
// the components' context instead for the nodes it made; a component's next
// render replaces what was written here.

// Find returns the first element matching the selector.
func (d *Document) Find(selector string) (changeset.NodeID, bool) {
	n, err := d.ref.Query(selector)
	if err != nil || n == nil {
		return 0, false
	}
	return n.ID(), true
}

// Edit applies changes to the page as one change set of the host's own,
// outside the numbering of any component context mounted in the page.
func (d *Document) Edit(changes ...changeset.Change) error {
	return d.Apply(changeset.ChangeSet{Version: changeset.Version, Sequence: hostEdit, Changes: changes})
}

// SetTextContent replaces the content of an element with one text node.
func (d *Document) SetTextContent(n changeset.NodeID, text string) error {
	if d.defer_ > 0 {
		// Inside an event the page cannot be edited yet, and a second call
		// would not see the first: keep the latest text per element.
		if d.texts == nil {
			d.texts = map[changeset.NodeID]string{}
		}
		if _, ok := d.texts[n]; !ok {
			d.textOrder = append(d.textOrder, n)
		}
		d.texts[n] = text
		return nil
	}
	node := d.ref.Node(n)
	if node == nil {
		return fmt.Errorf("oneapp: node %d does not exist", n)
	}
	if kids := node.Children(); len(kids) == 1 && !kids[0].IsElement() {
		return d.Edit(changeset.NewSetText(kids[0].ID(), text))
	}
	var ch []changeset.Change
	for _, k := range node.Children() {
		ch = append(ch, changeset.NewRemove(k.ID()))
	}
	id := d.NewID()
	ch = append(ch, changeset.NewCreateText(id, text), changeset.NewInsert(n, id, 0))
	return d.Edit(ch...)
}

// NewID returns an id for a node a change set is about to create.
func (d *Document) NewID() changeset.NodeID {
	id := d.ids
	d.ids++
	return id
}

// SetAttribute sets an attribute of an element.
func (d *Document) SetAttribute(n changeset.NodeID, name, value string) error {
	return d.Edit(changeset.NewSetAttribute(n, name, value))
}

// SetStyle sets one inline style property of an element.
func (d *Document) SetStyle(n changeset.NodeID, property, value string) error {
	return d.Edit(changeset.NewSetStyle(n, property, value))
}

// SetClass adds or removes a class of an element.
func (d *Document) SetClass(n changeset.NodeID, class string, on bool) error {
	if on {
		return d.Edit(changeset.NewAddClass(n, class))
	}
	return d.Edit(changeset.NewRemoveClass(n, class))
}

// Focus moves the keyboard focus to an element.
func (d *Document) Focus(n changeset.NodeID) error { return d.Edit(changeset.NewFocus(n)) }

// On calls fn for events of the given type that reach the element, in the
// bubbling phase. It returns a function that removes the listener.
func (d *Document) On(n changeset.NodeID, typ string, fn func(*changeset.Event)) func() {
	p := d.PageID(n)
	if p == onerender.NoNode {
		return func() {}
	}
	l := d.page.AddEventListener(p, typ, func(e *onerender.Event) {
		ev := d.eventOf(n, e)
		d.protect(func() { fn(ev) })
		settle(e, ev)
		d.dirty = true
		d.afterListeners(e)
	}, onerender.ListenerOptions{})
	if d.hosted == nil {
		d.hosted = map[changeset.NodeID]map[string]int{}
	}
	if d.hosted[n] == nil {
		d.hosted[n] = map[string]int{}
	}
	d.hosted[n][typ]++
	removed := false
	return func() {
		if !removed {
			removed = true
			d.hosted[n][typ]--
			d.page.RemoveEventListener(l)
		}
	}
}

func (d *Document) protect(fn func()) {
	if d.opts.Protect != nil {
		d.opts.Protect(fn)
		return
	}
	fn()
}

// RaiseEvent dispatches an event of any type at an element, as a custom element
// does for its own events: data travels as the event's value, and the event
// bubbles when bubbles is set. Listeners a component registered for the type
// run before RaiseEvent returns.
func (d *Document) RaiseEvent(n changeset.NodeID, typ, data string, bubbles bool) error {
	p := d.PageID(n)
	if p == onerender.NoNode {
		return fmt.Errorf("oneapp: node %d does not exist", n)
	}
	ev := &onerender.Event{Type: typ, Bubbles: bubbles, Data: data}
	return d.Guard(func() { d.page.DispatchEvent(p, ev) })
}
