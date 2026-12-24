package oneapp

// Finding what changed in the page's styled tree, and keeping the bounds and
// lines of the nodes. Both visit every node of the page and allocate nothing
// for those that stayed as they were.

import (
	"hash/maphash"
	"math"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// textSeed seeds the fingerprints of laid out text.
var textSeed = maphash.MakeSeed()

// pageSig is what of a styled node the accessibility tree depends on.
type pageSig struct {
	kind         onerender.NodeKind
	parent, next onerender.NodeID
	flags        uint32
	transform    string
	text         string
}

// overflowFlags are the bits of pageSig.flags that hold the overflow values.
const overflowFlags = 0xff << 16

// scan compares the styled tree with the last one and marks what reads the
// nodes that differ. It reports whether any did.
func (t *axTree) scan(mark bool) (differs bool) {
	tree := t.w.doc.Page().Tree()
	n := tree.Len()
	for len(t.sigs) < n {
		t.sigs = append(t.sigs, pageSig{})
	}
	for i := range t.sigs {
		id := onerender.NodeID(i)
		var now pageSig
		if i < n && id != onerender.NoNode {
			now.kind = tree.Kind(id)
			switch now.kind {
			case onerender.NodeElement, onerender.NodeText:
				now.parent, now.next = tree.Parent(id), tree.NextSibling(id)
				if now.kind == onerender.NodeText {
					now.text = tree.Text(id)
				} else if st := tree.Style(id); st != nil {
					now.flags = uint32(st.Display) | uint32(st.Visible)<<8 | uint32(st.Collapse)<<12 |
						uint32(st.OverflowX)<<16 | uint32(st.OverflowY)<<20 | uint32(st.Position)<<24
					now.transform = st.Transform
				}
			default:
				now = pageSig{}
			}
		}
		was := t.sigs[i]
		if was == now {
			continue
		}
		t.sigs[i] = now
		differs = true
		if !mark {
			continue
		}
		t.dirtyPage(was.parent)
		t.dirtyPage(now.parent)
		if now.kind == onerender.NodeElement {
			t.dirtyPage(id)
			// All in a box that starts or stops clipping may be scrolled to.
			if (was.flags^now.flags)&overflowFlags != 0 && was.kind == now.kind {
				if el := t.w.doc.Ref().Node(t.w.doc.NodeOf(id)); el != nil {
					delete(t.scrollers, el.ID())
					t.dirtyDeep(el)
				}
			}
		}
	}
	return differs
}

// dirtyPage marks what reads a node of the page.
func (t *axTree) dirtyPage(id onerender.NodeID) {
	tree := t.w.doc.Page().Tree()
	for i := 0; id != onerender.NoNode && i < maxTextDepth; id, i = tree.Parent(id), i+1 {
		cid := t.w.doc.NodeOf(id)
		if cid == 0 || cid == changeset.WindowNode || cid == changeset.DocumentNode {
			continue
		}
		if el := t.w.doc.Ref().Node(cid); el != nil && el.Tag() != "" {
			t.dirtyElement(el)
			return
		}
	}
}

// geoSum sums up where a node of the page and all in it are laid out: the top
// left corner and a fingerprint of everything relative to it.
type geoSum struct {
	x, y   float64
	shape  uint64
	any    bool
	ownX   float64
	ownY   float64
	own    bool
	moving bool // it or a box around it moves without a layout
}

func mix(h uint64, v uint64) uint64 {
	h ^= v
	h *= 0x100000001b3
	return h ^ h>>29
}

// q rounds a distance for a fingerprint, so that the same layout moved gives
// the same one.
func q(v float64) uint64 { return uint64(int64(math.Round(v * 64))) }

// measure fills t.geo from the fragment tree.
func (t *axTree) measure() {
	p := t.w.doc.Page()
	tree := p.Tree()
	n := tree.Len()
	for len(t.geo) < n {
		t.geo = append(t.geo, geoSum{})
	}
	clear(t.geo)
	for len(t.frags) < n {
		t.frags = append(t.frags, nil)
	}
	for i := range t.frags {
		clear(t.frags[i])
		t.frags[i] = t.frags[i][:0]
	}
	t.moving = false
	root := p.Root()
	if root == nil {
		return
	}
	sx, sy := p.ScrollOffset(tree.Root()) // the viewport
	t.origins(root, -sx, -sy, false)
	t.shapes(root, -sx, -sy)
	t.sum(tree, tree.Root(), 0)
}

// offset is where the content of a fragment is scrolled to.
func (t *axTree) offset(f *onerender.Fragment) (float64, float64) {
	p := t.w.doc.Page()
	if f.Node == onerender.NoNode || f.Kind == onerender.FragText || f.Node == p.Tree().Root() {
		return 0, 0
	}
	st := p.Tree().Style(f.Node)
	if st == nil || st.OverflowX == onerender.OverflowVisible && st.OverflowY == onerender.OverflowVisible {
		return 0, 0
	}
	return p.ScrollOffset(f.Node)
}

func (t *axTree) origins(f *onerender.Fragment, px, py float64, moving bool) {
	x, y := px+f.X, py+f.Y
	if f.Box != nil && f.Node != onerender.NoNode && f.Kind != onerender.FragText {
		st := f.Box.Style
		// Where these are shown is not where the fragment tree has them.
		moving = moving || st.Position != onerender.PositionStatic && st.Position != onerender.PositionRelative ||
			st.Transform != "" || st.WritingMode != onerender.WritingModeHorizontalTb
	}
	if i := int(f.Node); f.Node != onerender.NoNode && i < len(t.geo) {
		g := &t.geo[i]
		if !g.own {
			g.ownX, g.ownY, g.own = x, y, true
		} else {
			g.ownX, g.ownY = min(g.ownX, x), min(g.ownY, y)
		}
		if moving {
			g.moving, t.moving = true, true
		}
	}
	dx, dy := t.offset(f)
	for _, c := range f.Children {
		t.origins(c, x-dx, y-dy, moving)
	}
}

func (t *axTree) shapes(f *onerender.Fragment, px, py float64) {
	x, y := px+f.X, py+f.Y
	if i := int(f.Node); f.Node != onerender.NoNode && i < len(t.geo) {
		g := &t.geo[i]
		h := mix(g.shape, q(x-g.ownX))
		h = mix(mix(mix(h, q(y-g.ownY)), q(f.W)), q(f.H))
		if f.Text != "" {
			h = mix(h, maphash.String(textSeed, f.Text))
		}
		for _, run := range f.Runs {
			for _, a := range run.Advances {
				h = mix(h, math.Float64bits(a))
			}
		}
		g.shape = h
		if f.Kind == onerender.FragText {
			t.frags[i] = append(t.frags[i], f)
		}
	}
	dx, dy := t.offset(f)
	for _, c := range f.Children {
		t.shapes(c, x-dx, y-dy)
	}
}

// sum adds to each node what is in it.
func (t *axTree) sum(tree *onerender.Tree, id onerender.NodeID, depth int) {
	i := int(id)
	if id == onerender.NoNode || i >= len(t.geo) || depth > maxTextDepth {
		return
	}
	g := &t.geo[i]
	g.x, g.y, g.any = g.ownX, g.ownY, g.own
	for c := tree.FirstChild(id); c != onerender.NoNode; c = tree.NextSibling(c) {
		t.sum(tree, c, depth+1)
		if k := &t.geo[c]; k.any {
			if !g.any {
				g.x, g.y, g.any = k.x, k.y, true
			} else {
				g.x, g.y = min(g.x, k.x), min(g.y, k.y)
			}
			g.moving = g.moving || k.moving
		}
	}
	h := uint64(0xcbf29ce484222325)
	if g.own {
		h = mix(mix(mix(h, q(g.ownX-g.x)), q(g.ownY-g.y)), g.shape)
	}
	for c := tree.FirstChild(id); c != onerender.NoNode; c = tree.NextSibling(c) {
		if k := &t.geo[c]; k.any {
			h = mix(mix(mix(h, q(k.x-g.x)), q(k.y-g.y)), k.shape)
		}
	}
	g.shape = h
}

// placeOf is the geometry of the page nodes that a tree node stands for.
func (t *axTree) placeOf(m *nodeInfo) (x, y float64, shape uint64, moving bool) {
	found := false
	add := func(id onerender.NodeID) {
		if i := int(id); id != onerender.NoNode && i < len(t.geo) && t.geo[i].any {
			g := &t.geo[i]
			if !found {
				x, y, found = g.x, g.y, true
			}
			shape = mix(mix(mix(shape, q(g.x-x)), q(g.y-y)), g.shape)
			moving = moving || g.moving
		}
	}
	if m.run {
		for _, id := range m.texts {
			add(id)
		}
	} else {
		add(m.seg.pid)
	}
	return x, y, shape, moving
}

// geometry gives the nodes their bounds and lines. Those whose layout only
// moved are moved with it; the rest are read from the page.
func (t *axTree) geometry() {
	p := t.w.doc.Page()
	layouts, scrolls := uint64(p.LayoutCount()), p.ScrollGeneration()
	all := layouts != t.frame.layouts || scrolls != t.frame.scrolls || t.moving
	t.frame.layouts, t.frame.scrolls = layouts, scrolls
	if !all && len(t.assembled) == 0 {
		return
	}
	t.measure()
	for id, m := range t.nodes {
		if m.seg == nil || m.seg == t.root && !m.run || m.el == nil && !m.run {
			continue
		}
		if !all && m.placed {
			continue
		}
		x, y, shape, moving := t.placeOf(m)
		if m.placed && !moving && shape == m.shape {
			dx, dy := (x-m.x)*t.scale, (y-m.y)*t.scale
			if dx != 0 || dy != 0 {
				n := t.s.nodes[id]
				n.Bounds.X += dx
				n.Bounds.Y += dy
				t.s.nodes[id] = n
				m.x, m.y = x, y
			}
			continue
		}
		m.x, m.y, m.shape, m.placed = x, y, shape, true
		t.place(id, m)
	}
}

// place reads a node's bounds, and where its text is, from the page.
func (t *axTree) place(id a11y.NodeID, m *nodeInfo) {
	page := t.w.doc.Page()
	n, ok := t.s.nodes[id]
	if !ok {
		return
	}
	z := t.scale
	var box a11y.Rect
	if !m.run {
		if r, ok := page.BoundingClientRect(m.seg.pid); ok {
			box = a11y.Rect{X: r.X * z, Y: r.Y * z, Width: r.W * z, Height: r.H * z}
		}
	}
	t.pieces = t.pieces[:0]
	for _, c := range m.texts {
		boxes := page.TextBoxes(c)
		var fs []*onerender.Fragment
		if int(c) < len(t.frags) {
			fs = t.frags[c]
		}
		for i, b := range boxes {
			r := a11y.Rect{X: b.Rect.X * z, Y: b.Rect.Y * z, Width: b.Rect.W * z, Height: b.Rect.H * z}
			if m.run {
				box = cover(box, r)
			}
			if i < len(fs) && fs[i].Text == b.Text {
				t.pieces = append(t.pieces, pieceOf(fs[i], r, z))
			}
		}
	}
	n.Bounds = box
	n.Lines = nil
	if len(m.texts) > 0 {
		n.Lines = linesOf(n.Text, t.pieces)
		// Lines are kept from the node's corner, so that they move with it.
		for i := range n.Lines {
			l := &n.Lines[i]
			l.Bounds.X -= box.X
			l.Bounds.Y -= box.Y
			for j := range l.Edges {
				l.Edges[j] -= box.X
			}
		}
	}
	t.s.nodes[id] = n
}

// node is a node of the snapshot with its lines in window coordinates.
func (s *snapshot) node(id a11y.NodeID) (a11y.Node, bool) {
	n, ok := s.nodes[id]
	if !ok || n.Lines == nil {
		return n, ok
	}
	lines := make([]a11y.TextLine, len(n.Lines))
	for i, l := range n.Lines {
		l.Bounds.X += n.Bounds.X
		l.Bounds.Y += n.Bounds.Y
		edges := make([]float64, len(l.Edges))
		for j, e := range l.Edges {
			edges[j] = e + n.Bounds.X
		}
		l.Edges = edges
		lines[i] = l
	}
	n.Lines = lines
	return n, true
}
