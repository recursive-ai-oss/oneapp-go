package oneapp

// What the page says about a node beyond its role, name and states: its
// language and description of itself, its place in a set, its relations to
// other nodes and the node a composite widget names as the focused one.

import (
	"slices"
	"strings"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// maxRelated bounds the elements one relation attribute names.
const maxRelated = 64

// pageIndex is what the tree looks up across the whole document. It is kept
// as elements come, change and go.
type pageIndex struct {
	ids     map[string][]*dom.Node        // elements by id
	labels  map[string][]*dom.Node        // label elements by the id they are for
	refs    map[string]map[*dom.Node]bool // elements by the ids they refer to
	dialogs map[*dom.Node]bool
	entries map[*dom.Node]indexEntry
	lang    map[changeset.NodeID]string // language by element, as found
	root    string                      // the language of the whole page
	parts   int                         // elements with a lang of their own
	closes  int                         // elements that can be closed: a dialog, details or popover
	order   map[*dom.Node]int           // document order, once asked for
	ref     *dom.Document
	// whether something around an element scrolls, by element
	scrolls map[changeset.NodeID]bool
}

// indexEntry is what one element puts in the index.
type indexEntry struct {
	id, forID string
	rel       string // the ids its relation attributes name
	other     string // the other ids it refers to
	lang      bool
	dialog    bool
	closes    bool
}

var relationAttributes = [...]string{"aria-labelledby", "aria-describedby", "aria-controls", "aria-errormessage", "aria-details", "aria-flowto"}

func entryOf(n *dom.Node) (e indexEntry) {
	e.id = attr(n, "id")
	if n.Tag() == "label" {
		e.forID = attr(n, "for")
	}
	for _, a := range relationAttributes {
		if v, ok := n.Attr(a); ok {
			e.rel += " " + v
		}
	}
	for _, a := range [...]string{"aria-activedescendant", "popovertarget", "commandfor"} {
		if v, ok := n.Attr(a); ok {
			e.other += " " + v
		}
	}
	_, e.lang = n.Attr("lang")
	_, popover := n.Attr("popover")
	e.closes = popover || n.Tag() == "dialog" || n.Tag() == "details"
	e.dialog = n.Tag() == "dialog"
	if r, ok := n.Attr("role"); ok && strings.Contains(strings.ToLower(r), "dialog") {
		e.dialog = true
	}
	return e
}

func (e indexEntry) referred() []string {
	if e.rel == "" && e.other == "" {
		return nil
	}
	return strings.Fields(e.rel + " " + e.other)
}

func (w *Window) documentLanguage() (lang string) {
	// The page's tree starts inside body, so the two above it are read here.
	doc := w.doc.HTMLDocument()
	if doc == nil {
		return ""
	}
	top := doc.DocumentElement()
	for n := top; n.Valid(); n = n.NextSibling() {
		if a, ok := n.Attribute("lang"); ok {
			lang = strings.TrimSpace(a.Value())
		}
		if n == top {
			for c := top.FirstChild(); c.Valid(); c = c.NextSibling() {
				if a, ok := c.Attribute("lang"); ok && c.Name() == "body" {
					return strings.TrimSpace(a.Value())
				}
			}
		}
	}
	return lang
}

func (w *Window) indexPage() *pageIndex {
	ref := w.doc.Ref()
	x := &pageIndex{ids: map[string][]*dom.Node{}, labels: map[string][]*dom.Node{}, refs: map[string]map[*dom.Node]bool{},
		dialogs: map[*dom.Node]bool{}, entries: map[*dom.Node]indexEntry{}, ref: ref, root: w.documentLanguage(),
		scrolls: map[changeset.NodeID]bool{}, lang: map[changeset.NodeID]string{}}
	for n := range ref.Elements() {
		x.add(n, nil)
	}
	return x
}

// add indexes an element, again if it is indexed already. changed is told
// what it put in the index before and what it puts there now.
func (x *pageIndex) add(n *dom.Node, changed func(*dom.Node, indexEntry)) {
	was, now := x.entries[n], entryOf(n)
	if was == now {
		return
	}
	if changed != nil {
		changed(n, was)
	}
	x.remove(n, was)
	if now != (indexEntry{}) {
		x.entries[n] = now
	}
	if now.id != "" {
		x.ids[now.id] = append(x.ids[now.id], n)
	}
	if now.forID != "" {
		at := slices.IndexFunc(x.labels[now.forID], func(l *dom.Node) bool { return before(n, l) })
		if at < 0 {
			at = len(x.labels[now.forID])
		}
		x.labels[now.forID] = slices.Insert(x.labels[now.forID], at, n)
	}
	for _, id := range now.referred() {
		if x.refs[id] == nil {
			x.refs[id] = map[*dom.Node]bool{}
		}
		x.refs[id][n] = true
	}
	if now.lang {
		x.parts++
	}
	if now.closes {
		x.closes++
	}
	if now.dialog {
		x.dialogs[n] = true
	}
	if changed != nil {
		changed(n, now)
	}
}

func (x *pageIndex) remove(n *dom.Node, e indexEntry) {
	if e == (indexEntry{}) {
		return
	}
	delete(x.entries, n)
	delete(x.dialogs, n)
	without := func(m map[string][]*dom.Node, k string) {
		if k == "" {
			return
		}
		if m[k] = slices.DeleteFunc(m[k], func(o *dom.Node) bool { return o == n }); len(m[k]) == 0 {
			delete(m, k)
		}
	}
	without(x.ids, e.id)
	without(x.labels, e.forID)
	for _, id := range e.referred() {
		if delete(x.refs[id], n); len(x.refs[id]) == 0 {
			delete(x.refs, id)
		}
	}
	if e.lang {
		x.parts--
	}
	if e.closes {
		x.closes--
	}
}

// sweep drops the elements that have left the document.
func (x *pageIndex) sweep(changed func(*dom.Node, indexEntry)) {
	for n, e := range x.entries {
		if !attached(n) {
			x.remove(n, e)
			changed(n, e)
		}
	}
}

// byID is the first element in document order with the id.
func (x *pageIndex) byID(id string) (first *dom.Node) {
	for _, n := range x.ids[id] {
		if first == nil || before(n, first) {
			first = n
		}
	}
	return first
}

func (x *pageIndex) labelsOf(id string) []*dom.Node { return x.labels[id] }

// referenced reports whether a relation names the element: an attribute that
// refers to it, or the label it is for a control.
func (x *pageIndex) referenced(n *dom.Node) bool {
	if id := attr(n, "id"); id != "" {
		for r := range x.refs[id] {
			if r != n && !x.ref.IsHidden(r) && slices.Contains(strings.Fields(x.entries[r].rel), id) {
				return true
			}
		}
	}
	if to := x.entries[n].forID; to != "" {
		if c := x.byID(to); c != nil && !x.ref.IsHidden(c) && !hasAttr(c, "aria-labelledby") {
			switch c.Tag() {
			case "input", "select", "textarea":
				return true
			}
		}
	}
	return false
}

// shown reports whether the element is not inside something closed: a dialog
// or popover that is not open, or the content of a closed details element. The
// page knows what a person opened; the reference document may not.
func (w *Window) shown(x *pageIndex, n *dom.Node) bool {
	if w.styledAway(n.ID()) {
		return false
	}
	if x.closes == 0 {
		return true
	}
	p := w.doc.Page()
	open := func(e *dom.Node) bool {
		n := p.DOMNode(w.doc.PageID(e.ID()))
		_, ok := n.Attribute("open")
		return ok
	}
	for e := n; e != nil; e = e.Parent() {
		if e.Tag() == "dialog" && !open(e) {
			return false
		}
		if _, popover := e.Attr("popover"); popover && !p.InTopLayer(w.doc.PageID(e.ID())) {
			return false
		}
		if d := e.Parent(); d != nil && d.Tag() == "details" && e.Tag() != "summary" && !open(d) {
			return false
		}
	}
	return true
}

// language is the lang of the element or of the nearest ancestor that has one
// (HTML, "the lang and xml:lang attributes").
func (x *pageIndex) language(n *dom.Node) string {
	if n == nil || x.parts == 0 {
		return x.root
	}
	if l, ok := x.lang[n.ID()]; ok {
		return l
	}
	l, ok := n.Attr("lang")
	if !ok {
		l = x.language(n.Parent())
	}
	x.lang[n.ID()] = l
	return l
}

// describe fills what the element's own attributes say (WAI-ARIA 1.2; HTML
// Accessibility API Mappings for the native ones).
func (x *pageIndex) describe(out *a11y.Node, n *dom.Node, st dom.States, role string) {
	if role != "generic" {
		out.RoleDescription = strings.TrimSpace(attr(n, "aria-roledescription"))
	}
	out.Shortcut = strings.TrimSpace(attr(n, "aria-keyshortcuts"))
	if out.Shortcut == "" {
		out.Shortcut = strings.TrimSpace(attr(n, "accesskey"))
	}
	out.Language = x.language(n)
	out.Current = st.Current
	// A combobox has a popup unless it says otherwise (aria-haspopup).
	if st.HasPopup != "" || out.Role == a11y.RoleComboBox && attr(n, "aria-haspopup") != "false" {
		out.States |= a11y.StateHasPopup
	}
	switch orientation(out.Role, st.Orientation) {
	case "horizontal":
		out.States |= a11y.StateHorizontal
	case "vertical":
		out.States |= a11y.StateVertical
	}
	if attr(n, "aria-multiselectable") == "true" || n.Tag() == "select" && hasAttr(n, "multiple") {
		setAttribute(out, "multiselectable", "true")
	}
}

// orientation is what aria-orientation says, else the role's implicit value.
func orientation(r a11y.Role, said string) string {
	if said == "horizontal" || said == "vertical" {
		return said
	}
	switch r {
	case a11y.RoleSlider, a11y.RoleSeparator, a11y.RoleTabList, a11y.RoleToolbar, a11y.RoleMenuBar:
		return "horizontal"
	case a11y.RoleScrollBar, a11y.RoleMenu, a11y.RoleListBox, a11y.RoleTree:
		return "vertical"
	}
	return ""
}

// attr is an attribute's value, "" when the element has none.
func attr(n *dom.Node, name string) string {
	v, _ := n.Attr(name)
	return v
}

func hasAttr(n *dom.Node, name string) bool {
	_, ok := n.Attr(name)
	return ok
}

func setAttribute(n *a11y.Node, name, value string) {
	if n.Attributes == nil {
		n.Attributes = map[string]string{}
	}
	n.Attributes[name] = value
}

// insideScroller reports whether the page or a box around the element has
// somewhere to scroll, so that asking to bring it into view can mean something.
func (w *Window) insideScroller(x *pageIndex, n *dom.Node) bool {
	p := n.Parent()
	if p == nil {
		return false
	}
	if v, ok := x.scrolls[p.ID()]; ok {
		return v
	}
	page := w.doc.Page()
	id := w.doc.PageID(p.ID())
	if p.ID() == changeset.Root {
		id = page.ScrollingElement()
	}
	m, ok := page.ScrollMetrics(id)
	v := ok && m.Scrollable && (m.MaxScrollTop > m.MinScrollTop || m.MaxScrollLeft > m.MinScrollLeft) || w.insideScroller(x, p)
	x.scrolls[p.ID()] = v
	return v
}

// mayRelate reports whether the element can have a relation, so that the
// many that cannot cost nothing.
func (x *pageIndex) mayRelate(n *dom.Node) bool {
	switch n.Tag() {
	case "table", "input", "select", "textarea":
		return true
	}
	for _, a := range [...]string{"aria-labelledby", "aria-describedby", "aria-controls", "aria-errormessage", "aria-details", "aria-flowto"} {
		if hasAttr(n, a) {
			return true
		}
	}
	return false
}

// setKind groups the roles whose items make one set; 0 is no set.
func setKind(r a11y.Role) int {
	switch r {
	case a11y.RoleListItem:
		return 1
	case a11y.RoleOption:
		return 2
	case a11y.RoleMenuItem, a11y.RoleMenuItemCheckBox, a11y.RoleMenuItemRadio:
		return 3
	case a11y.RoleRadioButton:
		return 4
	case a11y.RoleTab:
		return 5
	case a11y.RoleTreeItem:
		return 6
	}
	return 0
}

// focusOn makes a node the one the snapshot reports as focused.
func (s *snapshot) focusOn(id a11y.NodeID, n a11y.Node) {
	if old, ok := s.nodes[s.focus]; ok {
		old.States &^= a11y.StateFocused
		s.nodes[s.focus] = old
	}
	n.States |= a11y.StateFocusable | a11y.StateFocused
	s.nodes[id] = n
	s.focus = id
}
