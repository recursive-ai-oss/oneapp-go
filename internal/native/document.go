package native

import (
	"errors"
	"fmt"
	"recursiveai.org/go/oneapp/host"
	"strconv"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// ErrProperty is returned (wrapped) when a change set sets a property that the
// document does not know and no ElementHook claims.
var ErrProperty = errors.New("oneapp: unknown element property; supply an ElementHook (the app's ElementInterop) to receive custom element properties")

// ErrNoProxy is returned (wrapped) when a component asks for the typed proxy of
// a custom element and the document's [ElementHook] supplies none.
var ErrNoProxy = errors.New("oneapp: no element proxy; make the ElementHook implement oneui.ElementProxyHost to supply typed proxies")

// ElementHook receives what the document cannot apply by itself for custom
// elements: properties other than value and checked, and the event types a
// component listens for. Methods run while a change set is applied, on the UI
// goroutine; they must not edit the component tree.
type ElementHook interface {
	// SetProperty is called for every property a component sets on a custom
	// element. value is nil, a string, a bool or a float64.
	SetProperty(node changeset.NodeID, tag, name string, value any) error
	// AddListener and RemoveListener report the event types listened for.
	AddListener(node changeset.NodeID, typ string)
	RemoveListener(node changeset.NodeID, typ string)
	// Created reports a new element after the change set that made it was applied.
	Created(node changeset.NodeID, tag string)
	// Removed reports an element that left the document.
	Removed(node changeset.NodeID)
}

// Edit's change sets carry hostEdit in place of a sequence number, so a
// component context mounted in the same page keeps its own numbering.
const hostEdit uint64 = 1<<64 - 1

// Options configure a Document.
type Options struct {
	// HTML is the initial page; empty means an empty page whose body is the
	// root container components mount into.
	HTML string
	// Page are the options of the onerender page (viewport, scale, fonts, resolvers).
	Page onerender.Options
	// Host is what the page's components reach through host.Of.
	Host host.Host
	// Hook receives custom element traffic; nil makes custom properties an error.
	Hook ElementHook
	// OnError hears about problems with no caller to return to (a change set
	// that was queued behind an event and then refused).
	OnError func(error)
	// Protect, when set, runs each event listener, so the host can deal with
	// a panic in one without ending the event for the others.
	Protect func(fn func())
	// OnRejected hears of each change refused for its size.
	OnRejected func(*RejectedChange)
}

// Document is the native backend's document: it applies change sets to an
// onehtml document, keeps an onerender page in step and routes the page's
// DOM events back to the component context. It implements changeset.Sink and
// changeset.Queries and is used from one goroutine.
type Document struct {
	observer func([]changeset.Change)
	// Decorate, when set, draws over each painted page: what a host lays on
	// top of the document without putting it in the document.
	Decorate func(*onerender.DisplayList)

	dropped    []string
	compEnding bool // the pre-edit string was emptied
	opts       Options
	doc        *onehtml.Document
	page       *onerender.Page
	ref        *dom.Document // reference document: selectors and the accessibility tree

	byID  map[changeset.NodeID]int
	byIdx map[int]changeset.NodeID
	root  changeset.NodeID
	head  int // arena index of <head>
	sheet map[string]bool

	sheetIdx  map[string]int    // arena index of each sheet's <style>
	sheetText map[string]string // the text each sheet shows now
	sheetOver map[string]string // replacements, for sheets not added yet

	listeners map[changeset.NodeID]map[string]onerender.ListenerID
	pageIDs   map[onerender.NodeID]changeset.NodeID
	disp      changeset.Dispatcher

	defer_ int
	queue  []changeset.ChangeSet
	post   []func()
	// applying counts the change sets being applied, entering is set while the
	// page handles a press of Enter, and hosted counts the listeners added
	// with On.
	applying int
	entering bool
	hosted   map[changeset.NodeID]map[string]int
	dirty    bool // the page changed since the last Frame
	nextSeq  uint64
	refSeq   uint64 // commits applied to ref

	texts     map[changeset.NodeID]string // SetTextContent calls made during events
	textOrder []changeset.NodeID
	p         painter
	ids       changeset.NodeID // next id for nodes made from HTML
	canvases  map[changeset.NodeID]*pageCanvas
	mounts    *mounted
	fs        FullscreenHost
	playback  map[changeset.NodeID]*mediaExtra // what the engine's elements do not keep
}

// New returns a document showing opts.HTML.
func New(opts Options) (*Document, error) {
	html := opts.HTML
	if strings.TrimSpace(html) == "" {
		html = "<!DOCTYPE html><html><head></head><body></body></html>"
	}
	// A Go string is UTF-8; only a page that declares otherwise is read
	// another way.
	doc, err := onehtml.ParseBytes([]byte(html), onehtml.WithDefaultEncoding("utf-8"))
	if err != nil {
		return nil, err
	}
	d := &Document{
		opts: opts, doc: doc,
		byID: map[changeset.NodeID]int{}, byIdx: map[int]changeset.NodeID{},
		sheet:     map[string]bool{},
		listeners: map[changeset.NodeID]map[string]onerender.ListenerID{},
		pageIDs:   map[onerender.NodeID]changeset.NodeID{},
		ref:       dom.New(), nextSeq: 1, ids: changeset.FirstID,
	}
	body := doc.Body()
	if !valid(body) {
		return nil, errors.New("oneapp: the page has no body")
	}
	d.root = changeset.Root
	d.byID[d.root] = body.Index()
	d.byIdx[body.Index()] = d.root
	d.head = doc.Head().Index()
	d.page = onerender.NewPage(opts.Page)
	if err := d.page.LoadDocument(doc); err != nil {
		return nil, err
	}
	d.mirrorHTML(body)
	d.routeBodyKeys()
	d.page.SetEventObserver(nil)
	d.page.SetAttributeEditor(d.editAttribute)
	d.dirty = true
	return d, nil
}

// mirrorHTML gives every node that came with the HTML an id and a place in
// the reference document, so selectors and the accessibility tree see it.
func (d *Document) mirrorHTML(body onehtml.Node) {
	var cs changeset.ChangeSet
	cs.Version = 3
	var walk func(parent changeset.NodeID, n onehtml.Node)
	walk = func(parent changeset.NodeID, n onehtml.Node) {
		for c := range n.Children() {
			id := d.ids
			d.ids++
			d.byID[id] = c.Index()
			d.byIdx[c.Index()] = id
			if c.Kind() == onehtml.TextNode {
				cs.Changes = append(cs.Changes, changeset.NewCreateText(id, c.Data()))
				cs.Changes = append(cs.Changes, changeset.NewInsert(parent, id, 0))
				continue
			}
			if !c.IsElement() {
				d.ids--
				delete(d.byID, id)
				delete(d.byIdx, c.Index())
				continue
			}
			cs.Changes = append(cs.Changes, changeset.NewCreateElement(id, c.Name()))
			for a := range c.Attrs() {
				cs.Changes = append(cs.Changes, changeset.NewSetAttribute(id, a.Name(), a.Value()))
			}
			walk(id, c)
			cs.Changes = append(cs.Changes, changeset.NewInsert(parent, id, 0))
		}
	}
	walk(d.root, body)
	if len(cs.Changes) > 0 {
		d.report(d.applyRef(cs))
	}
}

// Observe has fn told of each change set, once the reference document has
// applied it, and of the attributes the page edits itself. Nil stops it.
func (d *Document) Observe(fn func([]changeset.Change)) { d.observer = fn }

// Page returns the onerender page. It belongs to the document: edit through
// Apply, and read geometry from it.
func (d *Document) Page() *onerender.Page { return d.page }

// Ref returns the reference document that tracks the same change sets. It
// answers selector queries and computes the accessibility tree; its boxes
// are not set, so geometry comes from Page.
func (d *Document) Ref() *dom.Document { return d.ref }

// HTMLDocument returns the current onehtml snapshot.
func (d *Document) HTMLDocument() *onehtml.Document { return d.current() }

// current is the document the page shows. The person's edits of a
// contenteditable element make new snapshots in the page, and an edit started
// from an older one would load the page afresh, losing them and the focus.
func (d *Document) current() *onehtml.Document {
	if d.page != nil {
		if doc := d.page.Document(); doc != nil {
			d.doc = doc
		}
	}
	return d.doc
}

// LiveText returns the text the page holds in an element now, what the person typed
// into an editing host included.
func (d *Document) LiveText(n changeset.NodeID) (string, bool) {
	idx, ok := d.byID[n]
	if !ok {
		return "", false
	}
	nd := d.current().NodeAt(idx)
	if !valid(nd) {
		return "", false
	}
	return nd.TextContent(), true
}

// SetDispatcher connects the component context that hears the page's events.
func (d *Document) SetDispatcher(x changeset.Dispatcher) { d.disp = x }

// Dirty reports whether something changed since TakeDirty last answered.
func (d *Document) Dirty() bool { return d.dirty }

// TakeDirty returns and clears the dirty flag.
func (d *Document) TakeDirty() bool { v := d.dirty; d.dirty = false; return v }

// MarkDirty records a change made outside Apply (an input event, a scroll).
func (d *Document) MarkDirty() { d.dirty = true }

// PageID returns the page's node for a change-set id, or NoNode.
func (d *Document) PageID(n changeset.NodeID) onerender.NodeID {
	switch n {
	case changeset.WindowNode:
		return onerender.NodeWindow
	case changeset.DocumentNode:
		return onerender.NodeDocument
	}
	idx, ok := d.byID[n]
	if !ok {
		return onerender.NoNode
	}
	nd := d.current().NodeAt(idx)
	if !valid(nd) {
		return onerender.NoNode
	}
	return d.page.NodeOf(nd)
}

// NodeOf returns the change-set id of a page node, of the window or of the
// document, or 0.
func (d *Document) NodeOf(p onerender.NodeID) changeset.NodeID {
	switch {
	case p == onerender.NodeWindow:
		return changeset.WindowNode
	case p == onerender.NodeDocument:
		return changeset.DocumentNode
	case p <= onerender.NoNode:
		return 0
	}
	nd := d.page.DOMNode(p)
	if !valid(nd) {
		return 0
	}
	return d.byIdx[nd.Index()]
}

// Apply applies a change set. Inside a page event it is queued and applied as
// soon as the event call returns, because the page must not be edited while
// it dispatches (changeset.Sink: a sink is not re-entered).
func (d *Document) Apply(cs changeset.ChangeSet) error {
	if d.defer_ > 0 {
		d.queue = append(d.queue, changeset.ChangeSet{Version: cs.Version, Sequence: cs.Sequence, Changes: append([]changeset.Change(nil), cs.Changes...)})
		return nil
	}
	err := d.applyNow(cs)
	if e2 := d.drain(); err == nil {
		err = e2
	}
	return err
}

// Guard runs fn, a call into the page that may raise events, and applies the
// change sets those events' handlers produced once it returns.
func (d *Document) Guard(fn func()) error {
	d.defer_++
	fn()
	d.defer_--
	if d.defer_ == 0 {
		return d.drain()
	}
	return nil
}

func (d *Document) drain() error {
	var first error
	for len(d.queue) > 0 || len(d.post) > 0 || len(d.textOrder) > 0 {
		if err := d.applyQueued(); first == nil {
			first = err
		}
		if len(d.textOrder) > 0 {
			n := d.textOrder[0]
			d.textOrder = d.textOrder[1:]
			text := d.texts[n]
			delete(d.texts, n)
			if d.ref.Node(n) != nil {
				d.report(d.SetTextContent(n, text))
			}
		}
		if len(d.post) > 0 {
			p := d.post
			d.post = nil
			d.defer_++
			for _, f := range p {
				f()
			}
			d.defer_--
		}
	}
	return first
}

// ElementProxy implements [oneui.ElementProxyHost], so the context picks the
// document up with no option. The native document has no scripted custom
// elements: a typed element (a struct marked //oneui:element) is a Go value the
// application owns, which receives the element's properties through
// [ElementHook.SetProperty] and raises its [oneui.Signal] events itself. The
// hook supplies that value by also implementing [oneui.ElementProxyHost];
// without it the request is refused with [ErrNoProxy].
func (d *Document) ElementProxy(node changeset.NodeID, tag string) (any, error) {
	if h, ok := d.opts.Hook.(oneui.ElementProxyHost); ok {
		return h.ElementProxy(node, tag)
	}
	return nil, fmt.Errorf("%w (<%s>)", ErrNoProxy, tag)
}

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", changeset.ErrChangeSet, fmt.Sprintf(format, a...))
}

func (d *Document) applyNow(cs changeset.ChangeSet) error {
	d.applying++
	defer func() { d.applying-- }()
	if cs.Version > changeset.VersionTopLayer {
		return bad("version %d is newer than %d", cs.Version, changeset.VersionTopLayer)
	}
	if cs.Sequence != hostEdit && cs.Sequence != d.nextSeq {
		return bad("sequence %d, expected %d", cs.Sequence, d.nextSeq)
	}
	cs = d.limit(cs)
	// The reference document checks the protocol (ids, cycles).
	if err := d.applyRefRun(cs, 0); err != nil {
		return err
	}
	if d.observer != nil {
		d.observer(cs.Changes)
	}
	if cs.Sequence != hostEdit {
		d.nextSeq = cs.Sequence + 1
	}
	ed := d.current().Edit()
	made := map[changeset.NodeID]onehtml.Node{}
	var after []func()
	var created []changeset.NodeID
	get := func(id changeset.NodeID) (onehtml.Node, error) {
		if n, ok := made[id]; ok {
			return n, nil
		}
		idx, ok := d.byID[id]
		if !ok {
			return onehtml.Node{}, bad("node %d does not exist", id)
		}
		n := d.doc.NodeAt(idx)
		if !valid(n) {
			return onehtml.Node{}, bad("node %d is gone", id)
		}
		return n, nil
	}
	remember := func(id changeset.NodeID, n onehtml.Node) {
		made[id] = n
		d.byID[id] = n.Index()
		d.byIdx[n.Index()] = id
	}
	var firstErr error
	fail := func(err error) {
		if firstErr == nil && err != nil {
			firstErr = err
		}
	}
	// commit shows the page the edits so far and runs what follows them. A
	// dialog, popover or fullscreen command acts on the page as the changes
	// before it left it, so it commits first and a new edit starts after it.
	commit := func() {
		res := ed.Commit()
		if res != nil && res.New != nil {
			d.doc = res.New
			// Handles held in made belong to the editor's snapshots; the
			// indexes in byID stay valid across commits.
			clear(made)
			// A node made and not yet inserted changes nothing, but it is only
			// in the new snapshot: the page takes that one too, so that a later
			// set can insert the node.
			if res.New != res.Old {
				// Updating can raise events (a removed element loses focus).
				d.defer_++
				_, err := d.page.Update(res.New, res)
				d.defer_--
				fail(err)
			}
		}
		d.dirty = true
		run := after
		after = nil
		d.defer_++
		for _, f := range run {
			f()
		}
		d.defer_--
	}
	for i, c := range cs.Changes {
		if firstErr != nil {
			break
		}
		switch c.Kind {
		case changeset.CreateElement, changeset.CreateElementNS:
			ns := onehtml.HTML
			name := c.Name
			if c.Kind == changeset.CreateElementNS {
				if c.Value == changeset.SVGNamespace {
					ns = onehtml.SVG
				}
			}
			n, err := ed.CreateElement(name, ns)
			if err != nil {
				fail(err)
				break
			}
			remember(c.Node, n)
			created = append(created, c.Node)
		case changeset.CreateText:
			n, err := ed.CreateText(c.Value)
			if err != nil {
				fail(err)
				break
			}
			remember(c.Node, n)
		case changeset.Insert, changeset.Move:
			p, e1 := get(c.Node)
			ch, e2 := get(c.Other)
			if e1 != nil || e2 != nil {
				fail(errors.Join(e1, e2))
				break
			}
			var ref onehtml.Node
			if c.Before != 0 {
				if ref, e1 = get(c.Before); e1 != nil {
					fail(e1)
					break
				}
			}
			fail(ed.InsertBefore(p, ch, ref))
		case changeset.Remove:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			var gone []changeset.NodeID
			collect := func(x onehtml.Node) {
				if id, ok := d.byIdx[x.Index()]; ok {
					gone = append(gone, id)
				}
			}
			collect(n)
			for x := range n.Descendants() {
				collect(x)
			}
			if err := ed.Remove(n); err != nil {
				fail(err)
				break
			}
			after = append(after, func() {
				for _, id := range gone {
					d.forget(id)
				}
			})
		case changeset.SetAttribute:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.SetAttribute(n, c.Name, c.Value))
		case changeset.RemoveAttribute:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.RemoveAttribute(n, c.Name))
		case changeset.SetText:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.ReplaceText(n, c.Value))
		case changeset.AddClass:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.AddClass(n, c.Name))
		case changeset.RemoveClass:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.RemoveClass(n, c.Name))
		case changeset.SetStyle:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.SetStyle(n, c.Name, c.Value, false))
		case changeset.RemoveStyle:
			n, err := get(c.Node)
			if err != nil {
				fail(err)
				break
			}
			fail(ed.RemoveStyle(n, c.Name))
		case changeset.AddStyleSheet:
			if d.sheet[c.Name] {
				break
			}
			d.sheet[c.Name] = true
			if o, ok := d.sheetOver[c.Name]; ok {
				c.Value = o // a reloaded sheet wins over the compiled text
			}
			if d.sheetText == nil {
				d.sheetText, d.sheetIdx = map[string]string{}, map[string]int{}
			}
			d.sheetText[c.Name] = c.Value
			head := d.doc.NodeAt(d.head)
			st, err := ed.CreateElement("style", onehtml.HTML)
			if err != nil {
				fail(err)
				break
			}
			tx, err := ed.CreateText(c.Value)
			if err != nil {
				fail(err)
				break
			}
			d.sheetIdx[c.Name] = st.Index()
			fail(errors.Join(ed.SetAttribute(st, "data-oneui-sheet", c.Name), ed.AppendChild(st, tx), ed.AppendChild(head, st)))
		case changeset.SetProperty:
			id, name, val := c.Node, c.Name, c.Value
			if _, err := get(id); err != nil {
				fail(err)
				break
			}
			// Protocol 4: a typed null on a form property is the empty value
			// (HTML: value reflects "" and checked reflects false).
			if c.ValueKind == changeset.ValueNull {
				val = ""
			}
			switch name {
			case "value":
				after = append(after, func() { d.setValue(id, val) })
			case "checked":
				after = append(after, func() { d.setChecked(id, val == "true") })
			default:
				if d.opts.Hook == nil {
					fail(fmt.Errorf("%w: %q on node %d; set an element hook to receive properties of custom elements", ErrProperty, name, id))
					break
				}
				tag := d.ref.Node(id).Tag()
				fail(d.opts.Hook.SetProperty(id, tag, name, typedValue(c)))
			}
		case changeset.AddListener:
			id, typ := c.Node, c.Name
			if !global(id) {
				if _, err := get(id); err != nil {
					fail(err)
					break
				}
			}
			after = append(after, func() { d.addListener(id, typ) })
		case changeset.RemoveListener:
			id, typ := c.Node, c.Name
			after = append(after, func() { d.removeListener(id, typ) })
		case changeset.Focus:
			id := c.Node
			after = append(after, func() { d.focus(id) })
		case changeset.ScrollIntoView:
			id := c.Node
			after = append(after, func() { d.page.ScrollIntoView(d.PageID(id)) })
		case changeset.ScrollTo, changeset.ScrollBy:
			id, kind := c.Node, c.Kind
			l, t := c.Name, c.Value
			after = append(after, func() { d.scroll(id, kind, l, t) })
		case changeset.ShowModal, changeset.ShowDialog, changeset.CloseDialog, changeset.ShowPopover,
			changeset.HidePopover, changeset.TogglePopover, changeset.RequestFullscreen, changeset.ExitFullscreen:
			if c.Kind != changeset.ExitFullscreen {
				if _, err := get(c.Node); err != nil {
					fail(err)
					break
				}
			}
			commit()
			d.topLayer(c)
			fail(d.applyRefRun(cs, i+1))
			ed = d.current().Edit()
		default:
			fail(bad("unknown change kind %d", c.Kind))
		}
	}
	commit()
	if d.opts.Hook != nil {
		for _, id := range created {
			d.opts.Hook.Created(id, d.ref.Node(id).Tag())
		}
	}
	d.openMedia(created)
	return firstErr
}

// typedValue is the Go value a hook receives for a SetProperty: nil, string,
// bool or float64. Protocol 4 sets say what they carry; an untyped value
// (protocol 3) is text where "null", "true" and "false" keep their old meaning.
func typedValue(c changeset.Change) any {
	switch c.ValueKind {
	case changeset.ValueNull:
		return nil
	case changeset.ValueText:
		return c.Value
	case changeset.ValueBool:
		return c.Value == "true"
	case changeset.ValueNumber:
		return c.Number
	}
	return propertyValue(c.Value)
}

func propertyValue(s string) any {
	switch s {
	case "null":
		return nil
	case "true":
		return true
	case "false":
		return false
	}
	return s
}

func (d *Document) forget(id changeset.NodeID) {
	if m := d.listeners[id]; m != nil {
		for _, l := range m {
			d.page.RemoveEventListener(l)
		}
		delete(d.listeners, id)
	}
	delete(d.playback, id)
	if d.fs != nil && d.fs.FullscreenElement() == id {
		d.fs.ExitFullscreen() // Fullscreen API, the removing steps
	}
	if idx, ok := d.byID[id]; ok {
		delete(d.byIdx, idx)
	}
	delete(d.byID, id)
	if d.opts.Hook != nil {
		d.opts.Hook.Removed(id)
	}
}

func (d *Document) setValue(id changeset.NodeID, v string) {
	if p := d.PageID(id); p != onerender.NoNode {
		d.page.SetValue(p, v)
	}
}

func (d *Document) setChecked(id changeset.NodeID, v bool) {
	if p := d.PageID(id); p != onerender.NoNode {
		d.page.SetChecked(p, v)
	}
}

func (d *Document) focus(id changeset.NodeID) {
	if p := d.PageID(id); p != onerender.NoNode {
		d.page.Focus(p, onerender.FocusOptions{})
	}
}

func parseCSSNumber(s string) (float64, bool) {
	if s == "" || s == "null" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f != f || f > 1e15 || f < -1e15 {
		return 0, err == nil
	}
	return f, true
}

func (d *Document) scroll(id changeset.NodeID, kind changeset.Kind, l, t string) {
	p := d.PageID(id)
	if p == onerender.NoNode {
		return
	}
	x, y := d.page.ScrollOffset(p)
	lv, lok := parseCSSNumber(l)
	tv, tok := parseCSSNumber(t)
	if kind == changeset.ScrollTo {
		if lok {
			x = lv
		}
		if tok {
			y = tv
		}
	} else {
		x += lv
		y += tv
	}
	d.page.ScrollTo(p, x, y)
}

// global reports whether id names the window or the document, which are not
// nodes of the tree.
func global(id changeset.NodeID) bool {
	return id == changeset.WindowNode || id == changeset.DocumentNode
}

func (d *Document) addListener(id changeset.NodeID, typ string) {
	// The element hook hears about elements only.
	if d.opts.Hook != nil && !global(id) {
		d.opts.Hook.AddListener(id, typ)
	}
	p := d.PageID(id)
	if p == onerender.NoNode {
		return
	}
	m := d.listeners[id]
	if m == nil {
		m = map[string]onerender.ListenerID{}
		d.listeners[id] = m
	}
	if _, ok := m[typ]; ok {
		return
	}
	opt := onerender.ListenerOptions{}
	if typ == "wheel" || typ == "touchstart" || typ == "touchmove" {
		opt.Blocking = true
	}
	m[typ] = d.page.AddEventListener(p, typ, func(e *onerender.Event) { d.deliver(id, e) }, opt)
}

func (d *Document) removeListener(id changeset.NodeID, typ string) {
	if d.opts.Hook != nil && !global(id) {
		d.opts.Hook.RemoveListener(id, typ)
	}
	if m := d.listeners[id]; m != nil {
		if l, ok := m[typ]; ok {
			d.page.RemoveEventListener(l)
			delete(m, typ)
		}
	}
}

// deliver converts a page event into the protocol's event and hands it to the
// context for the node whose listener is running.
func (d *Document) deliver(id changeset.NodeID, e *onerender.Event) {
	if d.disp == nil {
		return
	}
	ev := d.eventOf(id, e)
	d.protect(func() { d.disp.Dispatch(id, ev) })
	settle(e, ev)
	d.dirty = true
	d.afterListeners(e)
}

func protoModifiers(m onerender.Modifiers) changeset.Modifiers {
	var r changeset.Modifiers
	if m&onerender.ModShift != 0 {
		r |= changeset.ModShift
	}
	if m&onerender.ModControl != 0 {
		r |= changeset.ModControl
	}
	if m&onerender.ModAlt != 0 {
		r |= changeset.ModAlt
	}
	if m&onerender.ModMeta != 0 {
		r |= changeset.ModMeta
	}
	return r
}

// BoundingClientRect implements changeset.Queries.
func (d *Document) BoundingClientRect(n changeset.NodeID) (changeset.Rect, bool) {
	p := d.PageID(n)
	if p == onerender.NoNode {
		return changeset.Rect{}, false
	}
	r, ok := d.page.BoundingClientRect(p)
	if !ok {
		return changeset.Rect{}, false
	}
	return changeset.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, true
}

// ViewportSize implements changeset.Queries.
func (d *Document) ViewportSize() changeset.Size {
	w, h := d.page.Viewport()
	return changeset.Size{W: w, H: h}
}

// ScrollMetrics implements changeset.Queries.
func (d *Document) ScrollMetrics(n changeset.NodeID) (changeset.ScrollMetrics, bool) {
	p := d.PageID(n)
	if p == onerender.NoNode {
		return changeset.ScrollMetrics{}, false
	}
	m, ok := d.page.ScrollMetrics(p)
	if !ok {
		return changeset.ScrollMetrics{}, false
	}
	return changeset.ScrollMetrics{ScrollLeft: m.ScrollLeft, ScrollTop: m.ScrollTop,
		ScrollWidth: float64(m.ScrollWidth), ScrollHeight: float64(m.ScrollHeight),
		ClientWidth: float64(m.ClientWidth), ClientHeight: float64(m.ClientHeight)}, true
}

// TabbableNodes implements changeset.Queries.
func (d *Document) TabbableNodes(root changeset.NodeID) []changeset.NodeID {
	var out []changeset.NodeID
	for _, p := range d.page.TabOrder() {
		id := d.NodeOf(p)
		if id != 0 && id != root && d.ref.Contains(root, id) && !d.IsInert(id) {
			out = append(out, id)
		}
	}
	return out
}

// ActiveElement implements changeset.Queries.
func (d *Document) ActiveElement() changeset.NodeID {
	f := d.page.Focused()
	if f == onerender.NoNode {
		return 0
	}
	return d.NodeOf(f)
}

// Contains implements changeset.Queries.
func (d *Document) Contains(a, n changeset.NodeID) bool { return d.ref.Contains(a, n) }

// IsInert implements changeset.Queries.
func (d *Document) IsInert(n changeset.NodeID) bool {
	if p := d.PageID(n); p != onerender.NoNode && d.page.Inert(p) {
		return true // the page knows which dialog is modal
	}
	return d.ref.IsInert(n)
}

var _ changeset.Sink = (*Document)(nil)
var _ changeset.Queries = (*Document)(nil)

func valid(n onehtml.Node) bool { return n.Kind() != onehtml.InvalidNode }

// SheetText returns the text of the style sheet added under key, as the page
// shows it now.
func (d *Document) SheetText(key string) (string, bool) {
	t, ok := d.sheetText[key]
	return t, ok
}

// ReplaceStyleSheet swaps the text of the style sheet added under key for css
// and restyles the page. A sheet that is not in the page yet gets css when it
// is added, so a component that appears later shows the new look too.
func (d *Document) ReplaceStyleSheet(key, css string) error {
	if d.sheetOver == nil {
		d.sheetOver = map[string]string{}
	}
	d.sheetOver[key] = css
	idx, ok := d.sheetIdx[key]
	if !ok {
		return nil
	}
	ed := d.current().Edit()
	tx, err := ed.CreateText(css)
	if err != nil {
		ed.Discard()
		return err
	}
	if err := ed.ReplaceChildren(d.doc.NodeAt(idx), tx); err != nil {
		ed.Discard()
		return err
	}
	res := ed.Commit()
	if res != nil && res.New != nil {
		d.doc = res.New
		if !res.Empty() {
			if _, err := d.page.Update(res.New, res); err != nil {
				return err
			}
		}
	}
	d.sheetText[key] = css
	d.dirty = true
	return nil
}

// PortableHost implements [host.Provider].
func (d *Document) PortableHost() host.Host { return d.opts.Host }
