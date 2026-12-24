package oneapp

// The find bar in the accessibility tree. It is a page of its own drawn over
// the window's, so its nodes are made here, with ids apart from the page's.

import (
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
)

const (
	findNodeBase = 1 << 42
	findBarNode  = a11y.NodeID(findNodeBase)
)

// The nodes under the bar, in reading order.
const (
	findInputNode = findBarNode + 1 + iota
	findCountNode
	findPrevNode
	findNextNode
	findCloseNode
)

// addFindBar puts the open find bar in the tree, after the page.
func (w *Window) addFindBar(s *snapshot) {
	f := w.text.find
	if f == nil {
		return
	}
	ox, oy := f.origin(w)
	z := w.pageScale()
	box := func(id string) a11y.Rect {
		if n, ok := f.doc.Find(id); ok {
			if r, ok := f.doc.BoundingClientRect(n); ok {
				return a11y.Rect{X: (ox + r.X) * z, Y: (oy + r.Y) * z, Width: r.W * z, Height: r.H * z}
			}
		}
		return a11y.Rect{}
	}
	bar := a11y.Node{ID: findBarNode, Parent: s.root, Role: a11y.RoleSearch, Name: "Find in page", Bounds: box("#bar")}
	add := func(n a11y.Node) {
		n.Parent = findBarNode
		s.nodes[n.ID] = n
		bar.Children = append(bar.Children, n.ID)
	}
	query := f.query
	in := a11y.Node{ID: findInputNode, Role: a11y.RoleSearchField, Name: "Find in page", Text: query, Value: query,
		Bounds: box("#q"), States: a11y.StateFocusable, Actions: []a11y.Action{a11y.ActionFocus, a11y.ActionSetValue}}
	if st, ok := f.doc.Page().State(f.input); ok {
		in.SelectionStart, in.SelectionEnd = charOffset(st.Value, st.SelectionStart), charOffset(st.Value, st.SelectionEnd)
	}
	add(in)
	if f.label != "" {
		add(a11y.Node{ID: findCountNode, Role: a11y.RoleStatus, Name: f.label, Text: f.label, Live: a11y.LivePolite, Bounds: box("#n")})
	}
	// The count is announced each time it changes, from empty too.
	s.live = append(s.live, liveRegion{id: findCountNode, text: f.label, live: "polite", atomic: true})
	for _, b := range []struct {
		id       a11y.NodeID
		sel, say string
	}{{findPrevNode, "#prev", "Previous match"}, {findNextNode, "#next", "Next match"}, {findCloseNode, "#close", "Close find bar"}} {
		add(a11y.Node{ID: b.id, Role: a11y.RoleButton, Name: b.say, Bounds: box(b.sel),
			States: a11y.StateFocusable, Actions: []a11y.Action{a11y.ActionPress}})
	}
	s.nodes[findBarNode] = bar
	root := s.nodes[s.root]
	root.Children = append(root.Children, findBarNode)
	s.nodes[s.root] = root
	if f.focused {
		s.focusOn(findInputNode, s.nodes[findInputNode])
	}
}

// findAction carries out a request for a node of the find bar.
func (w *Window) findAction(id a11y.NodeID, action a11y.Action, args a11y.ActionArgs) bool {
	f := w.text.find
	if f == nil {
		return false
	}
	switch {
	case id == findInputNode && action == a11y.ActionFocus:
		f.focused = true
		f.doc.Page().Focus(f.input, onerender.FocusOptions{})
		w.findDirty()
	case id == findInputNode && action == a11y.ActionSetValue:
		w.findSet(f, args.Text)
	case id == findPrevNode && action == a11y.ActionPress:
		w.findStep(f, false)
	case id == findNextNode && action == a11y.ActionPress:
		w.findStep(f, true)
	case id == findCloseNode && action == a11y.ActionPress:
		w.closeFind()
	default:
		return false
	}
	return true
}
