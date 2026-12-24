package oneapp

import (
	"slices"

	"recursiveai.org/go/oneplatform/a11y"
)

// maxChanges is the most changes told one by one.
const maxChanges = 512

// changesBetween lists what assistive technology has to be told after the tree
// old became now. A screen reader speaks a state, a value or typed text only
// when it is told of the change, so each is named on its node. Nodes are
// visited in reading order.
func changesBetween(old, now *snapshot) []a11y.Notification {
	var out []a11y.Notification
	seen := map[a11y.NodeID]bool{}
	var walk func(id a11y.NodeID)
	walk = func(id a11y.NodeID) {
		n, ok := now.nodes[id]
		if !ok || seen[id] {
			return
		}
		seen[id] = true
		if o, existed := old.nodes[id]; existed {
			out = appendChanges(out, o, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(now.root)
	return finishChanges(out, now.root, old.focus, now.focus)
}

// changes is [changesBetween] for the nodes the last update touched.
func (t *axTree) changes() []a11y.Notification {
	type touched struct {
		id    a11y.NodeID
		place []int // the child numbers that lead to it from the root
	}
	var list []touched
	for id, old := range t.before {
		n, ok := t.s.nodes[id]
		if old == nil || !ok || len(appendChanges(nil, *old, n)) == 0 {
			continue
		}
		var place []int
		for c, p := id, n.Parent; p != 0; c, p = p, t.s.nodes[p].Parent {
			place = append(place, slices.Index(t.s.nodes[p].Children, c))
		}
		slices.Reverse(place)
		list = append(list, touched{id, place})
	}
	slices.SortFunc(list, func(a, b touched) int { return slices.Compare(a.place, b.place) })
	var out []a11y.Notification
	for _, c := range list {
		out = appendChanges(out, *t.before[c.id], t.s.nodes[c.id])
	}
	return finishChanges(out, t.s.root, t.was, t.s.focus)
}

// appendChanges appends what to tell of a node that was o and is n.
func appendChanges(out []a11y.Notification, o, n a11y.Node) []a11y.Notification {
	id := n.ID
	add := func(k a11y.NotificationKind, id a11y.NodeID) {
		out = append(out, a11y.Notification{Kind: k, Node: id})
	}
	if !slices.Equal(o.Children, n.Children) {
		add(a11y.NotifyStructure, id)
	}
	if o.Name != n.Name {
		add(a11y.NotifyName, id)
	}
	if o.States != n.States {
		add(a11y.NotifyStates, id)
	}
	text := holdsText(n)
	switch {
	case text && o.Text != n.Text:
		add(a11y.NotifyValue, id)
		offset, removed, added := textChange(o.Text, n.Text)
		out = append(out, a11y.Notification{Kind: a11y.NotifyText, Node: id, Offset: offset, Removed: removed, Text: added})
	case o.Value != n.Value || rangeValueOf(o) != rangeValueOf(n),
		isStaticText(n.Role) && o.Name == n.Name && o.Text != n.Text:
		add(a11y.NotifyValue, id)
	}
	if text && (o.SelectionStart != n.SelectionStart || o.SelectionEnd != n.SelectionEnd) {
		add(a11y.NotifySelection, id)
	}
	return out
}

func finishChanges(out []a11y.Notification, root, was, focus a11y.NodeID) []a11y.Notification {
	add := func(k a11y.NotificationKind, id a11y.NodeID) {
		out = append(out, a11y.Notification{Kind: k, Node: id})
	}
	// The bridges queue a bounded number: a page changed all over says so
	// once, so that the focus change after it is not lost.
	if len(out) > maxChanges {
		out = []a11y.Notification{{Kind: a11y.NotifyStructure, Node: root}}
	}
	if focus != 0 && focus != was {
		add(a11y.NotifyFocus, focus)
	}
	return out
}

func rangeValueOf(n a11y.Node) a11y.Range {
	if n.Range == nil {
		return a11y.Range{}
	}
	return *n.Range
}
