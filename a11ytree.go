package oneapp

// The accessibility tree is kept from frame to frame and only what changed is
// built again.
//
// It is made of segments, one for the body, one for each element with a node
// of its own and one for each other block. A segment holds, in reading order,
// its runs of text and the segments below it, so a change inside it is read
// again without reading its neighbours. What changed comes from the change
// sets applied to the document (attributes, subtrees added and removed), from
// a comparison of the page's styled tree with the last one (text, generated
// content, what style sheets show and hide) and from the state the page holds
// itself (controls, focus, top layer, scrolling). The comparison and the pass
// that moves bounds visit every node of the page but allocate nothing.

import (
	"slices"
	"strings"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// segment is one retained piece of the tree.
type segment struct {
	id      changeset.NodeID
	pid     onerender.NodeID // NoNode for an element the page does not render
	el      *dom.Node        // nil for the body
	up      *segment
	node    bool   // the element has a node of its own
	role    string // its role, when it has one
	covered bool   // its text names a control: it is not read
	items   []axItem
	owned   []a11y.NodeID // the text and scroll nodes its last assembly made
	walk    bool          // its items have to be read again
	path    bool          // a segment below it changed, or its own fields did
}

// axItem is a child segment or a run of text.
type axItem struct {
	seg *segment
	run *textRun
}

// nodeInfo is what is kept of a node of the snapshot beside the node itself.
type nodeInfo struct {
	seg *segment  // the segment that wrote it
	el  *dom.Node // its element; nil for a text run
	// Where its text is, for lines: the text nodes of a run, or of a leaf
	// heading or paragraph.
	texts []onerender.NodeID
	run   bool
	// The geometry its bounds were taken from: see geometry.
	x, y   float64
	shape  uint64
	placed bool
	from   *textRun // the run it was made of
	made   int      // the assembly that last made or kept it
}

// attrChange is an element a change set named, and the attribute if it was one.
type attrChange struct {
	el   *dom.Node
	name string
}

type axTree struct {
	w      *Window
	doc    *native.Document
	s      *snapshot
	x      *pageIndex
	scale  float64
	root   *segment
	segs   map[changeset.NodeID]*segment
	nodes  map[a11y.NodeID]*nodeInfo
	modal  changeset.NodeID
	sigs   []pageSig
	geo    []geoSum
	frags  [][]*onerender.Fragment // text fragments by page node
	made   int
	top    []onerender.NodeID
	frame  struct{ layouts, scrolls uint64 }
	moving bool // some box moves without a layout: sticky, fixed or transformed

	changed []attrChange // since the last update
	removed bool
	stale   bool // too much changed to follow

	controls  map[a11y.NodeID]controlState
	hosts     map[a11y.NodeID][2]int
	scrollers map[changeset.NodeID]bool // boxes that may scroll, and whether they do
	parts     map[*segment]bool         // segments with scroll buttons or markers
	tables    map[a11y.NodeID]bool      // tables whose cells are told their place
	live      map[a11y.NodeID]liveRegion
	focused   a11y.NodeID
	was       a11y.NodeID // the focus before this update
	unfocused a11y.States // the focused node's states without the focus

	before    map[a11y.NodeID]*a11y.Node // nodes as they were before this update
	assembled []a11y.NodeID
	// The pieces of text of the node being placed.
	pieces []textPiece
}

type controlState struct {
	value             string
	checked, mixed    bool
	start, end, index int
}

// newAXTree builds the whole tree. UI goroutine only.
func newAXTree(w *Window) *axTree {
	t := &axTree{w: w, doc: w.doc, scale: w.pageScale(),
		s:    &snapshot{nodes: map[a11y.NodeID]a11y.Node{}, root: 1},
		segs: map[changeset.NodeID]*segment{}, nodes: map[a11y.NodeID]*nodeInfo{},
		controls: map[a11y.NodeID]controlState{}, hosts: map[a11y.NodeID][2]int{},
		scrollers: map[changeset.NodeID]bool{}, parts: map[*segment]bool{},
		tables: map[a11y.NodeID]bool{}, live: map[a11y.NodeID]liveRegion{},
		before: map[a11y.NodeID]*a11y.Node{}}
	p := w.doc.Page()
	p.Layout()
	t.x = w.indexPage()
	t.scan(false)
	t.top = p.TopLayer()
	t.modal = t.findModal()
	t.root = &segment{id: changeset.Root, pid: w.doc.PageID(changeset.Root), node: true, walk: true}
	t.segs[changeset.Root] = t.root
	t.finish()
	return t
}

// update brings the tree up to the page. It reports false, having changed
// nothing, when only building it again will do: another document or zoom,
// another modal dialog, another language of the whole page.
func (t *axTree) update() bool {
	w := t.w
	if t.stale || w.doc != t.doc || w.pageScale() != t.scale {
		return false
	}
	p := w.doc.Page()
	p.Layout()
	clear(t.before)
	t.was = t.s.focus
	t.assembled = t.assembled[:0]
	changed, removed := t.changed, t.removed
	t.changed, t.removed = t.changed[:0], false
	if w.documentLanguage() != t.x.root {
		return false
	}
	if removed {
		t.x.sweep(t.reindexed)
	}
	for _, c := range changed {
		t.apply(c)
	}
	if t.findModal() != t.modal {
		return false
	}
	t.topLayer()
	moved := t.scan(true)
	if uint64(p.LayoutCount()) != t.frame.layouts || p.ScrollGeneration() != t.frame.scrolls {
		moved = true
	}
	if moved {
		if !t.scrollability() {
			return false
		}
		for s := range t.parts {
			t.mark(s, false)
		}
	}
	t.states()
	t.root.path = true
	t.finish()
	return true
}

// finish reads again what is marked and then does what looks across the tree.
func (t *axTree) finish() {
	w := t.w
	clear(t.x.scrolls)
	clear(t.x.lang)
	t.x.order = nil
	// Focus is applied last; the node that had it is as assembly leaves it.
	if n, ok := t.s.nodes[t.focused]; ok && t.focused != 0 {
		n.States = t.unfocused
		t.put(t.focused, n)
	}
	t.focused, t.s.focus = 0, 0
	for id := range t.s.nodes {
		if id >= findNodeBase && id < textRunBase {
			t.drop(id)
		}
	}
	t.process(t.root)
	t.relate()
	t.focus()
	if w.text.find != nil {
		bar := &snapshot{nodes: map[a11y.NodeID]a11y.Node{1: t.s.nodes[1]}, root: 1}
		w.addFindBar(bar)
		for id, n := range bar.nodes {
			t.put(id, n)
		}
		if bar.focus != 0 {
			t.unfocus()
			t.s.focus = bar.focus
		}
		t.s.live = append(t.s.live[:0], bar.live...)
	} else {
		t.s.live = t.s.live[:0]
	}
	t.geometry()
	t.liveList()
}

// put stores a node, remembering what was there before this update.
func (t *axTree) put(id a11y.NodeID, n a11y.Node) {
	t.remember(id)
	t.s.nodes[id] = n
}

func (t *axTree) remember(id a11y.NodeID) {
	if _, ok := t.before[id]; ok {
		return
	}
	if old, ok := t.s.nodes[id]; ok {
		t.before[id] = &old
	} else {
		t.before[id] = nil
	}
}

func (t *axTree) drop(id a11y.NodeID) {
	t.remember(id)
	delete(t.s.nodes, id)
	delete(t.nodes, id)
	delete(t.controls, id)
	delete(t.hosts, id)
	delete(t.live, id)
	delete(t.tables, id)
}

// discard forgets a segment that is no longer part of the tree. A node that
// another segment has since made under the same id stays.
func (t *axTree) discard(s *segment) {
	if t.segs[s.id] == s {
		delete(t.segs, s.id)
	}
	delete(t.parts, s)
	for _, id := range s.owned {
		if n := t.nodes[id]; n != nil && n.seg == s {
			t.drop(id)
		}
	}
	if n := t.nodes[a11y.NodeID(s.id)]; n != nil && n.seg == s {
		t.drop(a11y.NodeID(s.id))
	}
	for _, it := range s.items {
		if it.seg != nil && it.seg.up == s {
			t.discard(it.seg)
		}
	}
}

// mark asks for a segment to be read again (walk) or only assembled again.
func (t *axTree) mark(s *segment, walk bool) {
	s.walk = s.walk || walk
	s.path = true
	for u := s.up; u != nil && !u.path; u = u.up {
		u.path = true
	}
}

// ownerOf is the segment of the element or of its nearest ancestor that has
// one.
func (t *axTree) ownerOf(el *dom.Node) *segment {
	for ; el != nil; el = el.Parent() {
		if s := t.segs[el.ID()]; s != nil {
			return s
		}
	}
	return t.root
}

// dirtyElement marks what reads an element: its own segment, and its parent's,
// which says whether it has a node at all. Names and descriptions taken from
// content reach the elements around it and those that refer to them.
func (t *axTree) dirtyElement(el *dom.Node) {
	if el == nil {
		return
	}
	t.mark(t.ownerOf(el), true)
	if up := el.Parent(); up != nil {
		t.mark(t.ownerOf(up), true)
	}
	for a := el; a != nil; a = a.Parent() {
		named := false // whether a has a node may rest on what is in it
		if id := attr(a, "id"); id != "" {
			for r := range t.x.refs[id] {
				t.mark(t.ownerOf(r), true)
				named = true
			}
		}
		if a.Tag() == "label" {
			t.dirtyControls(a)
			named = true
		}
		if up := a.Parent(); named && up != nil {
			t.mark(t.ownerOf(a), true)
			t.mark(t.ownerOf(up), true)
		}
	}
}

// dirtyControls marks the controls a label names.
func (t *axTree) dirtyControls(label *dom.Node) {
	if to := attr(label, "for"); to != "" {
		for _, c := range t.x.ids[to] {
			t.mark(t.ownerOf(c), true)
		}
		return
	}
	for c := range label.Descendants() {
		if s := t.segs[c.ID()]; s != nil {
			t.mark(s, true)
		}
	}
}

// dirtyDeep marks an element and everything below it: what it says of itself
// is inherited.
func (t *axTree) dirtyDeep(el *dom.Node) {
	t.dirtyElement(el)
	if s := t.segs[el.ID()]; s != nil {
		t.mark(s, true)
	}
	for c := range el.Descendants() {
		if s := t.segs[c.ID()]; s != nil {
			t.mark(s, true)
		}
		if e, ok := t.x.entries[c]; ok {
			t.reindexed(c, e)
		}
	}
	if e, ok := t.x.entries[el]; ok {
		t.reindexed(el, e)
	}
}

// inherited are the attributes that say something of an element's content too.
var inherited = map[string]bool{
	"lang": true, "disabled": true, "inert": true, "hidden": true, "aria-hidden": true, "aria-busy": true,
	"aria-live": true, "aria-atomic": true, "aria-relevant": true, "aria-disabled": true, "role": true,
	"contenteditable": true, "open": true, "popover": true,
}

// apply takes one element a change set named.
func (t *axTree) apply(c attrChange) {
	el := c.el
	if !attached(el) {
		return
	}
	switch c.name {
	case "children": // its content alone
	case "": // added
		t.x.add(el, t.reindexed)
		for d := range el.Descendants() {
			if d.Tag() != "" {
				t.x.add(d, t.reindexed)
			}
		}
	default:
		t.x.add(el, t.reindexed)
		if inherited[c.name] {
			t.dirtyDeep(el)
			return
		}
	}
	t.dirtyElement(el)
}

// reindexed marks what an element's ids, labels and references reach, before
// and after they change.
func (t *axTree) reindexed(el *dom.Node, e indexEntry) {
	for _, id := range append(e.referred(), e.id) {
		if id == "" {
			continue
		}
		for _, target := range t.x.ids[id] {
			t.mark(t.ownerOf(target), true)
			if up := target.Parent(); up != nil {
				t.mark(t.ownerOf(up), true)
			}
		}
		for r := range t.x.refs[id] {
			t.mark(t.ownerOf(r), true)
		}
		for _, l := range t.x.labels[id] {
			if up := l.Parent(); up != nil {
				t.mark(t.ownerOf(l), true)
				t.mark(t.ownerOf(up), true)
			}
		}
	}
	if e.forID != "" {
		for _, c := range t.x.ids[e.forID] {
			t.mark(t.ownerOf(c), true)
		}
	}
	if el.Tag() == "label" {
		t.dirtyControls(el)
	}
}

// attached reports whether the element is still in the document.
func attached(n *dom.Node) bool {
	for n.Parent() != nil {
		n = n.Parent()
	}
	return n.ID() == changeset.Root
}

// topLayer marks the elements that entered or left the top layer.
func (t *axTree) topLayer() {
	now := t.w.doc.Page().TopLayer()
	if slices.Equal(now, t.top) {
		return
	}
	for _, list := range [...][]onerender.NodeID{t.top, now} {
		for _, pid := range list {
			if slices.Contains(t.top, pid) && slices.Contains(now, pid) {
				continue
			}
			if el := t.w.doc.Ref().Node(t.w.doc.NodeOf(pid)); el != nil {
				t.dirtyDeep(el)
			}
		}
	}
	t.top = now
}

// findModal returns the topmost open modal dialog: while one is open, what is
// behind it is not there for assistive technology.
func (t *axTree) findModal() (found changeset.NodeID) {
	var at *dom.Node
	p, ref := t.w.doc.Page(), t.w.doc.Ref()
	for n := range t.x.dialogs {
		if r := ref.Role(n); r != "dialog" && r != "alertdialog" || ref.IsHidden(n) || !t.w.shown(t.x, n) || t.w.styledAway(n.ID()) {
			continue
		}
		// A dialog shown with showModal is modal without saying so (HTML-AAM).
		if attr(n, "aria-modal") != "true" && (n.Tag() != "dialog" || !p.InTopLayer(t.w.doc.PageID(n.ID()))) {
			continue
		}
		if at == nil || before(at, n) {
			at, found = n, n.ID()
		}
	}
	return found
}

// before reports whether a comes before b in document order.
func before(a, b *dom.Node) bool {
	depth := func(n *dom.Node) (d int) {
		for ; n != nil; n = n.Parent() {
			d++
		}
		return d
	}
	x, y := a, b
	dx, dy := depth(a), depth(b)
	for ; dx > dy; dx-- {
		x = x.Parent()
	}
	for ; dy > dx; dy-- {
		y = y.Parent()
	}
	if x == y {
		return x == a && a != b // an ancestor comes first
	}
	for x.Parent() != y.Parent() {
		x, y = x.Parent(), y.Parent()
	}
	if p := x.Parent(); p != nil {
		kids := p.Children()
		return slices.Index(kids, x) < slices.Index(kids, y)
	}
	return false
}

// states marks what the page changed by itself: controls a person worked, the
// selection of an editing host.
func (t *axTree) states() {
	for id, was := range t.controls {
		n := t.nodes[id]
		if n == nil || n.seg == nil {
			continue
		}
		if now, ok := t.control(n.seg.pid); !ok || now != was {
			// The options of a list are selected by it.
			if n.el.Tag() == "select" {
				t.dirtyDeep(n.el)
			}
			t.mark(n.seg, false)
		}
	}
	for id, was := range t.hosts {
		n := t.nodes[id]
		if n == nil || n.seg == nil {
			continue
		}
		if was != t.selection(n.seg.pid) {
			t.mark(n.seg, false)
		}
	}
}

// selection is the selected range of an editing host, zeros when the selection
// is not in it.
func (t *axTree) selection(host onerender.NodeID) [2]int {
	if from, to, ok := t.w.hostSelection(host); ok {
		return [2]int{from, to}
	}
	return [2]int{}
}

func (t *axTree) control(pid onerender.NodeID) (controlState, bool) {
	cs, ok := t.w.doc.Page().State(pid)
	if !ok {
		return controlState{}, false
	}
	return controlState{cs.Value, cs.Checked, cs.Indeterminate, cs.SelectionStart, cs.SelectionEnd, cs.SelectedIndex}, true
}

// scrollability marks the boxes that started or stopped having somewhere to
// scroll. It reports false when that is the page itself.
func (t *axTree) scrollability() bool {
	for id, was := range t.scrollers {
		if t.scrolls(id) == was {
			continue
		}
		if id == changeset.Root {
			return false
		}
		if el := t.w.doc.Ref().Node(id); el != nil {
			t.dirtyDeep(el)
		}
		t.scrollers[id] = !was
	}
	return true
}

func (t *axTree) scrolls(id changeset.NodeID) bool {
	p := t.w.doc.Page()
	pid := t.w.doc.PageID(id)
	if id == changeset.Root {
		pid = p.ScrollingElement()
	}
	m, ok := p.ScrollMetrics(pid)
	return ok && m.Scrollable && (m.MaxScrollTop > m.MinScrollTop || m.MaxScrollLeft > m.MinScrollLeft)
}

// process reads and assembles what is marked, children before parents.
func (t *axTree) process(s *segment) {
	if s.walk {
		t.walk(s)
	} else {
		for _, it := range s.items {
			if c := it.seg; c != nil && c.path {
				t.process(c)
			}
		}
	}
	s.walk, s.path = false, false
	if s.node {
		t.assemble(s)
	}
}

// reader reads one segment's content.
type reader struct {
	t       *axTree
	s       *segment
	old     map[changeset.NodeID]*segment
	items   []axItem
	run     textRun
	text    strings.Builder
	covered bool
}

// walk reads a segment's items again, keeping the segments below it that are
// not marked.
func (t *axTree) walk(s *segment) {
	r := &reader{t: t, s: s, covered: s.covered}
	for _, it := range s.items {
		if it.seg != nil {
			if r.old == nil {
				r.old = map[changeset.NodeID]*segment{}
			}
			r.old[it.seg.id] = it.seg
		}
	}
	switch {
	case s == t.root && t.modal != 0:
		if el := t.w.doc.Ref().Node(t.modal); el != nil {
			if role, ok := t.roleFor(el); ok {
				r.segment(el, t.w.doc.PageID(el.ID()), true, role)
			}
		}
	case s.pid != onerender.NoNode:
		tree := t.w.doc.Page().Tree()
		r.children(s.pid, 0)
		if s.el != nil && len(r.items) == 0 && r.text.Len() == 0 && tree.FirstChild(s.pid) == onerender.NoNode {
			r.elements(s.el, 0)
		}
	case s.el != nil:
		r.elements(s.el, 0)
	}
	r.flush()
	s.items = r.items
	for _, c := range r.old {
		if c != nil && c.up == s {
			t.discard(c)
		}
	}
}

// children reads the styled children of a node of the page.
func (r *reader) children(n onerender.NodeID, depth int) {
	if depth > maxTextDepth {
		return
	}
	t := r.t
	page := t.w.doc.Page()
	tree := page.Tree()
	for c := range tree.Children(n) {
		switch tree.Kind(c) {
		case onerender.NodeText:
			r.textNode(c, n)
		case onerender.NodeElement:
			if tree.IsSynthetic(c) && tree.PseudoKind(c) == onerender.PseudoNone || t.hiddenPage(c) {
				continue
			}
			var el *dom.Node
			if tree.PseudoKind(c) == onerender.PseudoNone {
				el = t.w.doc.Ref().Node(t.w.doc.NodeOf(c))
			}
			st := tree.Style(c)
			// A block, a line break and a list marker end a run.
			block := st != nil && !st.Display.IsInlineLevel() && st.Display != onerender.DisplayContents
			split := block || tree.Tag(c) == "br" || tree.PseudoKind(c) == onerender.PseudoMarker
			if el != nil {
				if t.w.doc.Ref().IsHidden(el) || !t.w.shown(t.x, el) {
					continue
				}
				if role, ok := t.roleFor(el); ok {
					r.flush()
					r.segment(el, c, true, role)
					continue
				}
			}
			covered := r.covered
			if tree.Tag(c) == "label" && el != nil && t.holdsNode(el) {
				r.covered = true // it names the control inside
			}
			switch {
			case el != nil && block:
				r.flush()
				r.segment(el, c, false, "")
			default:
				if split {
					r.flush()
				}
				r.children(c, depth+1)
				if split || covered != r.covered {
					r.flush()
				}
			}
			r.covered = covered
		}
	}
}

// elements reads the children of an element the page renders nothing of, such
// as the fallback content of a canvas.
func (r *reader) elements(el *dom.Node, depth int) {
	if depth > maxTextDepth {
		return
	}
	t := r.t
	for _, c := range el.Children() {
		if c.Tag() == "" || t.w.doc.Ref().IsHidden(c) || !t.w.shown(t.x, c) || t.w.styledAway(c.ID()) {
			continue
		}
		if role, ok := t.roleFor(c); ok {
			r.segment(c, t.w.doc.PageID(c.ID()), true, role)
		} else {
			r.elements(c, depth+1)
		}
	}
}

// segment adds the segment of a child element, read again only if it has to be.
func (r *reader) segment(el *dom.Node, pid onerender.NodeID, node bool, role string) {
	t := r.t
	id := el.ID()
	c := r.old[id]
	if c != nil && (c.node != node || c.covered != r.covered || c.up != r.s) {
		c = nil
	}
	if c == nil {
		c = &segment{id: id, up: r.s, node: node, covered: r.covered, walk: true}
		t.segs[id] = c
	} else {
		r.old[id] = nil
		c.walk = c.walk || c.pid != pid || c.role != role
		t.segs[id] = c
	}
	c.el, c.pid, c.role = el, pid, role
	if c.walk || c.path {
		t.process(c)
	}
	r.items = append(r.items, axItem{seg: c})
}

// textNode adds a text node to the run, if it shows.
func (r *reader) textNode(c, parent onerender.NodeID) {
	page := r.t.w.doc.Page()
	tree := page.Tree()
	st := tree.Style(parent)
	if st != nil && st.Visible != onerender.VisibilityVisible {
		return
	}
	data := tree.Text(c)
	if len(page.TextRects(c)) == 0 {
		// White space between two boxes may have none of its own.
		if r.text.Len() > 0 && strings.TrimSpace(data) == "" {
			r.text.WriteByte(' ')
		}
		return
	}
	if r.text.Len() == 0 {
		r.run = textRun{first: c, parent: parent, covered: r.covered,
			preserve: st != nil && st.Collapse != onerender.WhiteSpaceCollapseCollapse}
	}
	r.text.WriteString(data)
	r.run.texts = append(r.run.texts, c)
}

// flush ends the run.
func (r *reader) flush() {
	if r.text.Len() == 0 {
		return
	}
	text := r.text.String()
	r.text.Reset()
	if r.run.preserve {
		text = strings.Trim(text, "\n")
	} else {
		text = strings.Join(strings.Fields(text), " ")
	}
	if strings.TrimSpace(text) == "" {
		return
	}
	run := r.run
	run.text = text
	r.items = append(r.items, axItem{run: &run})
}

// hiddenPage reports whether an element and what is in it are not there for
// assistive technology (WAI-ARIA 1.2, "Excluding Elements").
func (t *axTree) hiddenPage(c onerender.NodeID) bool {
	page := t.w.doc.Page()
	tree := page.Tree()
	if v, ok := tree.Attr(c, "aria-hidden"); ok && v == "true" {
		return true
	}
	if st := tree.Style(c); st != nil && st.Display == onerender.DisplayNone {
		return true
	}
	return page.Inert(c)
}

// roleFor says whether an element has a node of its own, and with what role.
// Editing hosts and disclosure summaries have no role of their own but have to
// be reached; so have live regions and what a relation names.
func (t *axTree) roleFor(el *dom.Node) (string, bool) {
	ref := t.w.doc.Ref()
	// Visibility hides an element and not necessarily what is in it.
	if t.w.veiled(el.ID()) {
		return "", false
	}
	role := ref.Role(el)
	switch role {
	case "", "generic", "none", "presentation":
		switch {
		case isEditingHost(el):
			return "textbox", true
		case el.Tag() == "summary" && el.Parent() != nil && el.Parent().Tag() == "details":
			return "button", true
		}
		if _, _, ok := liveOf(ref, el); ok {
			return "generic", true
		}
		if t.x.referenced(el) && strings.TrimSpace(el.TextContent()) != "" && !t.holdsNode(el) {
			return "text", true
		}
		return "", false
	// Elements that only mark up words are passed over (WAI-ARIA 1.2:
	// emphasis, strong and their like), so that a sentence with them is read
	// as one text.
	case "emphasis", "strong", "subscript", "superscript", "code", "time", "insertion", "deletion", "term":
		if !ref.IsFocusable(el) && ref.AccessibleName(el) == "" {
			return "", false
		}
	}
	return role, true
}

// holdsNode reports whether something below the element has a node.
func (t *axTree) holdsNode(el *dom.Node) bool {
	for c := range el.Descendants() {
		if c.Tag() == "" || t.w.doc.Ref().IsHidden(c) {
			continue
		}
		if _, ok := t.roleFor(c); ok {
			return true
		}
	}
	return false
}
