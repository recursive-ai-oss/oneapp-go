package oneapp

// One node of the accessibility tree from its segment, and what looks across
// nodes: relations, the focus and the live regions.

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// content is a segment's items in reading order, those of the blocks in it
// among them.
type content struct {
	s     *segment
	items []axItem // nodes and runs
	nodes int
}

func (c *content) add(s *segment) {
	for _, it := range s.items {
		switch {
		case it.run != nil:
			c.items = append(c.items, it)
		case it.seg.node:
			c.items = append(c.items, it)
			c.nodes++
		default:
			c.add(it.seg)
		}
	}
}

// assemble makes a segment's node, the nodes below it being made already.
func (t *axTree) assemble(s *segment) {
	w := t.w
	id := a11y.NodeID(s.id)
	var parent a11y.NodeID
	for u := s.up; u != nil; u = u.up {
		if u.node {
			parent = a11y.NodeID(u.id)
			break
		}
	}
	c := content{s: s}
	c.add(s)
	var out a11y.Node
	meta := &nodeInfo{seg: s, el: s.el}
	switch {
	case s == t.root:
		out = a11y.Node{ID: 1, Role: a11y.RoleDocument, Name: w.title, Language: t.x.root}
		vw, vh := w.doc.Page().Viewport()
		out.Bounds = a11y.Rect{Width: vw * t.scale, Height: vh * t.scale}
		meta.placed = true
	case s.role == "text":
		text := strings.Join(strings.Fields(s.el.TextContent()), " ")
		out = a11y.Node{ID: id, Role: a11y.RoleStaticText, Name: text, Text: text, Language: t.x.language(s.el)}
	case s.role == "generic" && ariaRole(w.doc.Ref(), s.el) == "":
		out = a11y.Node{ID: id, Role: a11y.RoleGeneric, Language: t.x.language(s.el)}
	default:
		out = t.elementNode(s, c.nodes)
	}
	out.Parent = parent

	// A field's text is laid out in the boxes under it, read for lines and
	// character places.
	if holdsText(out) {
		meta.texts = t.textsUnder(nil, s.pid, 0)
	}

	// The text, unless the node's name or value says it already.
	use := useOf(out.Role, c.nodes)
	var own []string
	owned := s.owned
	s.owned = nil
	t.made++
	children := make([]a11y.NodeID, 0, len(c.items))
	for _, it := range c.items {
		if it.seg != nil {
			child := a11y.NodeID(it.seg.id)
			parts := w.scrollParts(it.seg.id)
			if len(parts.before)+len(parts.after) == 0 {
				children = append(children, child)
				continue
			}
			t.parts[s] = true
			for _, p := range parts.before {
				children = append(children, t.scrollPart(s, id, p))
			}
			children = append(children, child)
			for _, p := range parts.after {
				children = append(children, t.scrollPart(s, id, p))
			}
			continue
		}
		run := it.run
		if run.covered {
			continue
		}
		switch use {
		case textOwn:
			own = append(own, run.text)
			meta.texts = append(meta.texts, run.texts...)
		case textRead:
			// A legend or a heading that names its group is not read a second
			// time.
			if run.text == out.Name && s != t.root {
				continue
			}
			children = append(children, t.textNode(s, id, &out, run))
		}
	}
	if own != nil {
		text := strings.Join(own, " ")
		if out.Name == out.Text {
			out.Name = text
		}
		out.Text = text
	}
	out.Children = children
	for _, old := range owned {
		if n := t.nodes[old]; n != nil && n.seg == s && n.made != t.made {
			t.drop(old)
		}
	}
	t.liveNode(s, &out)
	if inside := t.containerAttributes(s); len(inside) > 0 {
		for _, a := range s.owned {
			if n := t.s.nodes[a]; n.Attributes == nil {
				n.Attributes = inside
				t.put(a, n)
			}
		}
	}
	// The focus is put back on the node after all are made.
	t.put(id, out)
	t.nodes[id] = meta
	t.placeSets(id)
	if out.Role == a11y.RoleTable {
		t.placeTable(id)
	}
	t.assembled = append(t.assembled, id)
}

// textsUnder appends the text nodes the page shows under a node, those it made
// for a control's content among them.
func (t *axTree) textsUnder(out []onerender.NodeID, n onerender.NodeID, depth int) []onerender.NodeID {
	if n == onerender.NoNode || depth > maxTextDepth {
		return out
	}
	tree := t.w.doc.Page().Tree()
	for c := range tree.Children(n) {
		if tree.Kind(c) == onerender.NodeText {
			if st := tree.Style(n); st == nil || st.Visible == onerender.VisibilityVisible {
				out = append(out, c)
			}
			continue
		}
		out = t.textsUnder(out, c, depth+1)
	}
	return out
}

// elementNode is what an element's role, attributes and state say of it.
func (t *axTree) elementNode(s *segment, nodes int) a11y.Node {
	w, x, n := t.w, t.x, s.el
	cid := n.ID()
	id := a11y.NodeID(cid)
	acc := w.doc.Ref().Accessible(n)
	acc.Role = s.role
	if n.Tag() == "summary" && acc.Name == "" {
		acc.Name = strings.Join(strings.Fields(n.TextContent()), " ")
	}
	out := a11y.Node{ID: id, Role: roleOf(&dom.AXNode{Node: n, Accessible: acc}), Name: acc.Name, Description: acc.Description}
	// macOS gives a disclosure's summary a role of its own (HTML-AAM).
	if p := n.Parent(); n.Tag() == "summary" && p != nil && p.Tag() == "details" && !hasAttr(n, "role") {
		setAttribute(&out, "tag", "summary")
	}
	st := acc.States
	out.Level = st.Level
	var f a11y.States
	focusable := w.doc.Ref().IsFocusable(n)
	if focusable {
		f |= a11y.StateFocusable
	}
	if st.Disabled {
		f |= a11y.StateDisabled
	}
	if st.Required {
		f |= a11y.StateRequired
	}
	if st.ReadOnly {
		f |= a11y.StateReadOnly
	}
	if st.Busy {
		f |= a11y.StateBusy
	}
	if st.Modal || n.Tag() == "dialog" && w.doc.Page().InTopLayer(w.doc.PageID(cid)) {
		f |= a11y.StateModal
	}
	if set, on := tri(st.Checked); set {
		if on {
			f |= a11y.StateChecked
		} else if st.Checked == dom.Mixed {
			f |= a11y.StateMixed
		}
	}
	switch st.Pressed {
	case dom.True:
		f |= a11y.StateChecked
	case dom.Mixed:
		f |= a11y.StateMixed
	}
	if set, on := tri(st.Selected); set {
		f |= a11y.StateSelectable
		if on {
			f |= a11y.StateSelected
		}
	}
	if set, on := tri(w.expanded(n, st.Expanded)); set {
		f |= a11y.StateExpandable
		if on {
			f |= a11y.StateExpanded
		}
	}
	if set, on := tri(st.Invalid); set && on {
		f |= a11y.StateInvalid
	}
	out.States = f
	out.Value = st.Value
	if st.HasRange {
		out.Range = &a11y.Range{Value: st.Now, Min: st.Min, Max: st.Max}
	}
	if cs, ok := t.control(s.pid); ok {
		t.controls[id] = cs
	}
	w.readControl(&out, n)
	if v := attr(n, "aria-valuetext"); v != "" && out.Range != nil {
		setAttribute(&out, "valuetext", v) // Core-AAM, AT-SPI column
	}
	x.describe(&out, n, st, acc.Role)
	if !st.Disabled {
		out.Actions = w.actionsOf(&out, n, focusable)
		if !st.ReadOnly && nativeNumber(n) {
			out.Actions = append(out.Actions, a11y.ActionSetValue)
		}
	}
	switch {
	case !t.insideScroller(n):
	case out.Actions == nil:
		out.Actions = scrollOnly
	default:
		out.Actions = append(out.Actions, a11y.ActionScrollIntoView)
	}
	// A combo box that is typed into holds text like any field. Its tag says so
	// while it is empty, which would otherwise read as a drop-down list.
	tag := n.Tag()
	typed := out.Role == a11y.RoleComboBox && (tag == "input" || tag == "textarea" || isEditingHost(n))
	if typed && (tag == "input" || tag == "textarea") {
		setAttribute(&out, "tag", tag)
	}
	if typed || out.Role == a11y.RoleTextField || out.Role == a11y.RoleTextArea {
		t.field(&out, s, st)
	}
	// Text of its own is read by character, word and line.
	if isStaticText(out.Role) && nodes == 0 || acc.Role == "caption" {
		if text := strings.TrimSpace(n.TextContent()); text != "" {
			out.Text = strings.Join(strings.Fields(text), " ")
			if nodes == 0 && out.Name == "" {
				out.Name = text
			}
		}
	}
	if out.Role == a11y.RoleTreeItem && out.Level == 0 {
		out.Level = 1
		for p := n.Parent(); p != nil; p = p.Parent() {
			if w.doc.Ref().Role(p) == "treeitem" {
				out.Level++
			}
		}
	}
	return out
}

// holdsText reports whether n is a field whose text is read and edited, a
// typed combo box among them.
func holdsText(n a11y.Node) bool {
	switch n.Role {
	case a11y.RoleTextField, a11y.RoleTextArea:
		return true
	case a11y.RoleComboBox:
		return n.Attributes["tag"] != "" || slices.Contains(n.Actions, a11y.ActionSetSelection)
	}
	return false
}

// field fills what a text field or an editing host holds.
func (t *axTree) field(out *a11y.Node, s *segment, st dom.States) {
	w, n := t.w, s.el
	out.Text = st.Value
	// What the person typed lives in the page's control; the reference
	// document learns of it only through the app's own state.
	if cs, ok := w.doc.Page().State(s.pid); ok {
		out.Text, out.Value = cs.Value, cs.Value
		out.SelectionStart = charOffset(cs.Value, cs.SelectionStart)
		out.SelectionEnd = charOffset(cs.Value, cs.SelectionEnd)
		if !st.Disabled {
			out.Actions = append(out.Actions, a11y.ActionSetSelection)
		}
	}
	out.Placeholder = attr(n, "placeholder")
	if !st.Disabled && !st.ReadOnly {
		out.Actions = append(out.Actions, a11y.ActionSetValue)
	}
	if isEditingHost(n) {
		// Its text is in the page, which the person's typing changes.
		if text, ok := w.doc.LiveText(n.ID()); ok {
			out.Text, out.Value = text, text
		}
		sel := t.selection(s.pid)
		if sel != [2]int{} {
			out.SelectionStart, out.SelectionEnd = sel[0], sel[1]
		}
		t.hosts[out.ID] = sel
		if !st.Disabled {
			out.Actions = append(out.Actions, a11y.ActionSetSelection)
		}
	}
	if out.Role == a11y.RoleTextArea {
		out.States |= a11y.StateMultiline
	}
	if attr(n, "type") == "password" {
		out.States |= a11y.StatePassword
		// A password is never readable: one bullet per character.
		out.Text = bullets(out.Text)
		out.Value = out.Text
	}
}

// insideScroller is [Window.insideScroller], noting the boxes that could
// start or stop scrolling.
func (t *axTree) insideScroller(n *dom.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		id := p.ID()
		if _, ok := t.scrollers[id]; ok {
			continue
		}
		if id != changeset.Root {
			st := t.w.doc.Page().Tree().Style(t.w.doc.PageID(id))
			if st == nil || st.OverflowX == onerender.OverflowVisible && st.OverflowY == onerender.OverflowVisible {
				continue
			}
		}
		t.scrollers[id] = t.scrolls(id)
	}
	return t.w.insideScroller(t.x, n)
}

// textNode makes the node of a run of text.
func (t *axTree) textNode(s *segment, parent a11y.NodeID, owner *a11y.Node, run *textRun) a11y.NodeID {
	w := t.w
	id := run.id
	if id == 0 {
		var ref changeset.NodeID
		if d := w.doc.Page().DOMNode(run.first); d.Valid() {
			ref = w.doc.NodeOf(run.first)
		}
		id = a11y.NodeID(textRunBase) + a11y.NodeID(ref)
		if ref == 0 {
			id = a11y.NodeID(generatedTextBase) + a11y.NodeID(run.first)
		}
		run.id = id
	}
	s.owned = append(s.owned, id)
	// A run that was not read again is as it was.
	if m := t.nodes[id]; m != nil && m.seg == s && m.from == run {
		m.made = t.made
		return id
	}
	n := a11y.Node{ID: id, Parent: parent, Role: a11y.RoleStaticText, Name: run.text, Text: run.text}
	if e := w.doc.Ref().Node(w.doc.NodeOf(run.parent)); e != nil {
		n.Language = t.x.language(e)
		// The text's parent stands for what holds it: something between it and
		// the page scrolls.
		if t.insideScroller(e) {
			n.Actions = scrollOnly
		}
	} else {
		n.Language = owner.Language
	}
	t.put(id, n)
	t.nodes[id] = &nodeInfo{seg: s, texts: run.texts, run: true, from: run, made: t.made}
	return id
}

// scrollPart makes the nodes of a scroll button or a group of markers.
func (t *axTree) scrollPart(s *segment, parent a11y.NodeID, p scrollPart) a11y.NodeID {
	made := &snapshot{nodes: map[a11y.NodeID]a11y.Node{}}
	id := t.w.addScrollPart(made, parent, p.ScrollControl, p.Markers)
	for c, n := range made.nodes {
		t.put(c, n)
		t.nodes[c] = &nodeInfo{seg: s, placed: true, made: t.made}
		s.owned = append(s.owned, c)
	}
	if made.focus != 0 {
		t.s.focus = made.focus
	}
	return id
}

// placeSets tells each item its place among its siblings, and lets
// aria-posinset and aria-setsize say otherwise for sets that are not all
// there.
func (t *axTree) placeSets(parent a11y.NodeID) {
	s := t.s
	var size, at [7]int
	children := s.nodes[parent].Children
	for _, c := range children {
		size[setKind(s.nodes[c].Role)]++
	}
	for _, c := range children {
		n := s.nodes[c]
		pos, set := 0, 0
		if k := setKind(n.Role); k != 0 {
			at[k]++
			pos, set = at[k], size[k]
		}
		// Most items say neither, and a failed parse costs an allocation.
		if m := t.nodes[c]; m != nil && m.el != nil {
			if v, ok := m.el.Attr("aria-posinset"); ok {
				if i, err := strconv.Atoi(v); err == nil && i > 0 {
					pos = i
				}
			}
			if v, ok := m.el.Attr("aria-setsize"); ok {
				if i, err := strconv.Atoi(v); err == nil && (i > 0 || i == -1) {
					set = i
				}
			}
		}
		if n.PosInSet != pos || n.SetSize != set {
			n.PosInSet, n.SetSize = pos, set
			// No notification says a place in a set, so what it was is not kept.
			t.s.nodes[c] = n
		}
	}
}

// liveNode gives a live region its attributes and keeps what it says, and
// marks what is inside one.
func (t *axTree) liveNode(s *segment, out *a11y.Node) {
	if s == t.root {
		return
	}
	if inside := t.containerAttributes(s.up); len(inside) > 0 {
		m := maps.Clone(inside)
		maps.Copy(m, out.Attributes)
		out.Attributes = m
	}
	r, attrs, ok := liveOf(t.w.doc.Ref(), s.el)
	if !ok {
		delete(t.live, out.ID)
		return
	}
	r.text = strings.Join(strings.Fields(s.el.TextContent()), " ")
	if len(out.Attributes) > 0 {
		m := maps.Clone(out.Attributes)
		maps.Copy(m, attrs)
		attrs = m
	}
	out.Attributes = attrs
	switch r.live {
	case "off":
		out.Live = a11y.LiveOff
	case "polite":
		out.Live = a11y.LivePolite
	case "assertive":
		out.Live = a11y.LiveAssertive
	}
	out.Text = r.text
	t.live[out.ID] = r
}

// containerAttributes are what the ARIA in AT-SPI mapping gives all that is
// inside a live region: those of the nearest one around or at s.
func (t *axTree) containerAttributes(s *segment) map[string]string {
	ref := t.w.doc.Ref()
	for ; s != nil && s != t.root; s = s.up {
		_, attrs, ok := liveOf(ref, s.el)
		if !ok {
			continue
		}
		inside := map[string]string{}
		for _, k := range [...]string{"live", "atomic", "relevant", "busy"} {
			if v := attrs[k]; v != "" {
				inside["container-"+k] = v
			}
		}
		return inside
	}
	return nil
}

// liveList lists the live regions in document order.
func (t *axTree) liveList() {
	from := len(t.s.live) // the find bar's count stays last
	for _, r := range t.live {
		t.s.live = append(t.s.live, r)
	}
	list := t.s.live
	slices.SortFunc(list[from:], func(a, b liveRegion) int {
		x, y := t.nodes[a.id].el, t.nodes[b.id].el
		if before(x, y) {
			return -1
		}
		return 1
	})
}

// relate records the relations of the nodes made again, and of those that
// refer to a node that appeared or went.
func (t *axTree) relate() {
	ref := t.w.doc.Ref()
	again := map[a11y.NodeID]bool{}
	for _, id := range t.assembled {
		if m := t.nodes[id]; m != nil && m.el != nil && t.x.mayRelate(m.el) {
			again[id] = true
		}
	}
	for id, old := range t.before {
		if _, ok := t.s.nodes[id]; ok == (old != nil) || id >= scrollPartBase {
			continue
		}
		if el := ref.Node(changeset.NodeID(id)); el != nil {
			for r := range t.x.refs[attr(el, "id")] {
				again[a11y.NodeID(r.ID())] = true
			}
			for _, c := range t.x.ids[t.x.entries[el].forID] {
				again[a11y.NodeID(c.ID())] = true
			}
		}
	}
	for id := range again {
		n, ok := t.s.nodes[id]
		m := t.nodes[id]
		if !ok || m == nil || m.el == nil {
			continue
		}
		rels := t.relations(m.el, n.States)
		if !slices.EqualFunc(rels, n.Relations, func(a, b a11y.Relation) bool {
			return a.Kind == b.Kind && slices.Equal(a.Targets, b.Targets)
		}) {
			n.Relations = rels
			t.put(id, n)
		}
	}
}

// relations are an element's (WAI-ARIA 1.2 relationship attributes; the label
// and caption elements of HTML).
func (t *axTree) relations(n *dom.Node, states a11y.States) (rels []a11y.Relation) {
	x := t.x
	named := func(name string) (out []*dom.Node) {
		for _, ref := range strings.Fields(attr(n, name)) {
			if to := x.byID(ref); to != nil && len(out) < maxRelated {
				out = append(out, to)
			}
		}
		return out
	}
	add := func(kind a11y.RelationKind, targets []*dom.Node) {
		var out []a11y.NodeID
		for _, to := range targets {
			if to == nil || to == n || len(out) >= maxRelated {
				continue
			}
			if _, ok := t.s.nodes[a11y.NodeID(to.ID())]; ok {
				out = append(out, a11y.NodeID(to.ID()))
			}
		}
		if out != nil {
			rels = append(rels, a11y.Relation{Kind: kind, Targets: out})
		}
	}
	labels := named("aria-labelledby")
	if len(labels) == 0 {
		switch {
		case n.Tag() == "table":
			if i := slices.IndexFunc(n.Children(), func(c *dom.Node) bool { return c.Tag() == "caption" }); i >= 0 {
				labels = []*dom.Node{n.Children()[i]}
			}
		case attr(n, "id") != "" && (n.Tag() == "input" || n.Tag() == "select" || n.Tag() == "textarea"):
			labels = x.labelsOf(attr(n, "id"))
		}
	}
	add(a11y.RelationLabelledBy, labels)
	add(a11y.RelationDescribedBy, named("aria-describedby"))
	add(a11y.RelationControls, named("aria-controls"))
	// aria-errormessage counts only while the value is invalid.
	if states.Has(a11y.StateInvalid) {
		add(a11y.RelationErrorMessage, named("aria-errormessage"))
	}
	add(a11y.RelationDetails, named("aria-details"))
	add(a11y.RelationFlowsTo, named("aria-flowto"))
	return rels
}

// unfocus takes the focus off the node that has it.
func (t *axTree) unfocus() {
	if n, ok := t.s.nodes[t.focused]; ok && t.focused != 0 {
		n.States = t.unfocused
		t.put(t.focused, n)
	}
	t.focused, t.s.focus = 0, 0
}

// focus marks the node the page's focus is on: the reference document never
// hears of a Tab or a click. It follows aria-activedescendant (WAI-ARIA 1.2,
// "Managing Focus") to the option a person has arrowed to.
func (t *axTree) focus() {
	part := t.s.focus
	active := t.w.doc.ActiveElement()
	id := a11y.NodeID(active)
	if _, ok := t.s.nodes[id]; !ok || active == 0 || active == changeset.Root {
		id = 0
	}
	if el := t.w.doc.Ref().Node(active); el != nil {
		if to := t.x.byID(attr(el, "aria-activedescendant")); to != nil && to != el {
			if _, ok := t.s.nodes[a11y.NodeID(to.ID())]; ok {
				id = a11y.NodeID(to.ID())
			}
		}
	}
	if id == 0 {
		t.s.focus = part
		return
	}
	n := t.s.nodes[id]
	t.focused, t.unfocused, t.s.focus = id, n.States, id
	n.States |= a11y.StateFocusable | a11y.StateFocused
	t.put(id, n)
}

// useOf decides what becomes of the text in a node, by its role and whether it
// holds nodes of its own.
func useOf(role a11y.Role, nodes int) textUse {
	switch role {
	case a11y.RoleButton, a11y.RoleToggleButton, a11y.RoleMenuButton, a11y.RoleLink, a11y.RoleCheckBox,
		a11y.RoleSwitch, a11y.RoleRadioButton, a11y.RoleTab, a11y.RoleOption, a11y.RoleMenuItem,
		a11y.RoleMenuItemCheckBox, a11y.RoleMenuItemRadio, a11y.RoleTooltip, a11y.RoleTreeItem,
		a11y.RoleTextField, a11y.RoleTextArea, a11y.RoleSearchField, a11y.RoleComboBox, a11y.RoleSlider,
		a11y.RoleSpinButton, a11y.RoleProgressBar, a11y.RoleMeter, a11y.RoleScrollBar, a11y.RoleSeparator,
		a11y.RoleImage, a11y.RoleStaticText:
		return textCovered
	case a11y.RoleHeading:
		if nodes == 0 {
			return textOwn
		}
		return textCovered
	case a11y.RoleParagraph:
		if nodes == 0 {
			return textOwn
		}
	case a11y.RoleCell, a11y.RoleColumnHeader, a11y.RoleRowHeader, a11y.RoleRow:
		// Named by their content; one that holds controls is walked into, and
		// the words between them are read there.
		if nodes == 0 {
			return textCovered
		}
	}
	return textRead
}

// ariaRole is the element's role, "" for the roles that give it no node.
func ariaRole(d *dom.Document, n *dom.Node) string {
	switch r := d.Role(n); r {
	case "generic", "none", "presentation":
		return ""
	default:
		return r
	}
}
