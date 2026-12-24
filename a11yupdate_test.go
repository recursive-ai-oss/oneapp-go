package oneapp

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneui/changeset"
)

const changingPage = `<html lang="en"><head></head><body>
<style>.gone{display:none} .veiled{visibility:hidden} .blk{display:block} .up{text-transform:uppercase}
.wide{padding-left:40px} .sc{height:90px;overflow:auto} .num::before{content:"No. "} .hot b{display:none}
.stick{position:sticky;top:0} .shift{transform:translateX(5px)}</style>
<h1 id="h">Orders</h1>
<div id="intro">Total: <b id="b">5</b> of <a href="#x" id="a">many</a> today</div>
<p id="p">A paragraph long enough to wrap onto a second line when the window is narrow, <span id="sp">with a part</span>.</p>
<div id="plain"><div id="d1">first block</div><div id="d2">second block</div></div>
<ul id="list"><li id="l1">one</li><li id="l2">two <b id="l2b">bold</b></li><li id="l3">three <a href="#y">link</a></li></ul>
<table id="t"><caption id="cap">Prices</caption><tr id="r1"><th id="th">item</th><th>cost</th></tr><tr><td id="c1">tea</td><td id="c2">2 <button id="edit">edit</button></td></tr></table>
<div class="sc" id="sc"><p id="s1">scrolled one</p><p id="s2">scrolled two</p><button id="s3">deep button</button><p>scrolled four</p><p>five</p></div>
<label for="in" id="lab">Name</label><input id="in" value="ab">
<label id="wrap"><input type="checkbox" id="box"> <span id="acc">Accept</span></label>
<input type="radio" name="g" id="ra1" aria-label="a"><input type="radio" name="g" id="ra2" aria-label="b">
<select id="sel" aria-label="size"><option>small</option><option>large</option></select>
<span id="hint">a hint</span><span id="err">wrong</span>
<button id="go" aria-describedby="hint" aria-errormessage="err">Go</button>
<details id="det"><summary id="sum">More</summary><p id="in-det">inside</p></details>
<p role="status" id="st">ready</p><div aria-live="polite" id="lr"><span id="lrs">quiet</span></div>
<div id="ce" contenteditable="true" aria-label="note">note <i>text</i></div>
<div role="listbox" tabindex="0" id="lb" aria-activedescendant="o1" aria-label="pick"><div role="option" id="o1">x</div><div role="option" id="o2">y</div></div>
<div popover id="pop"><button id="close">close</button></div><button popovertarget="pop" id="open">open</button>
<dialog id="dlg" aria-label="ask"><p id="q">sure?</p><button id="yes">yes</button></dialog>
<fieldset id="fs"><legend id="leg">Set</legend><button id="fb">inside set</button></fieldset>
<canvas id="cv"><button id="fallback">fallback</button></canvas>`

// randomly changes the page in one of the ways a program or a person does.
type changer struct {
	w    *Window
	r    *rand.Rand
	next changeset.NodeID
	made []changeset.NodeID
}

var changerIDs = []string{"h", "intro", "b", "a", "p", "sp", "plain", "d1", "d2", "list", "l1", "l2", "l2b", "l3", "t", "cap", "r1", "th",
	"c1", "c2", "edit", "sc", "s1", "s3", "lab", "in", "wrap", "box", "acc", "ra1", "sel", "hint", "err", "go", "det", "sum",
	"in-det", "st", "lr", "lrs", "ce", "lb", "o1", "o2", "pop", "open", "dlg", "q", "fs", "leg", "fb", "cv", "fallback"}

func (c *changer) element() (changeset.NodeID, string) {
	for {
		var id changeset.NodeID
		var name string
		if len(c.made) > 0 && c.r.IntN(5) == 0 {
			id, name = c.made[c.r.IntN(len(c.made))], "made"
		} else {
			name = changerIDs[c.r.IntN(len(changerIDs))]
			id, _ = c.w.doc.Find("#" + name)
		}
		if id != 0 && c.w.doc.Ref().Node(id) != nil {
			return id, name
		}
	}
}

var changerAttributes = [][2]string{{"class", "gone"}, {"class", "veiled"}, {"class", "blk"}, {"class", "up"}, {"class", "wide"},
	{"class", "num"}, {"class", "hot"}, {"class", "stick"}, {"class", "shift"}, {"class", "sc"}, {"aria-label", "labelled"},
	{"aria-labelledby", "hint sp"}, {"aria-describedby", "err"}, {"aria-controls", "l1 d2"}, {"aria-selected", "true"},
	{"aria-expanded", "false"}, {"aria-invalid", "true"}, {"disabled", ""}, {"hidden", ""}, {"aria-hidden", "true"},
	{"role", "button"}, {"role", "heading"}, {"role", "group"}, {"aria-live", "assertive"}, {"aria-busy", "true"}, {"lang", "fr"},
	{"aria-posinset", "7"}, {"aria-current", "page"}, {"aria-activedescendant", "o2"}, {"tabindex", "0"}, {"open", ""},
	{"id", "hint"}, {"for", "box"}, {"title", "titled"}, {"style", "display:none"}, {"style", "width:120px"}, {"inert", ""},
	{"colspan", "2"}, {"aria-rowindex", "9"}, {"aria-modal", "true"}}

func (c *changer) change(step func()) string {
	w := c.w
	d := w.doc
	id, name := c.element()
	node := d.Ref().Node(id)
	edit := func(changes ...changeset.Change) {
		if err := d.Edit(changes...); err != nil {
			panic(err)
		}
	}
	switch c.r.IntN(14) {
	case 0, 1, 2:
		a := changerAttributes[c.r.IntN(len(changerAttributes))]
		if _, has := node.Attr(a[0]); has && c.r.IntN(4) > 0 {
			if a[0] == "id" || a[0] == "for" {
				return "keep " + a[0]
			}
			edit(changeset.NewRemoveAttribute(id, a[0]))
			return "remove " + a[0] + " of " + name
		}
		if (a[0] == "id" || a[0] == "for") && node.Tag() != "label" && a[0] == "for" || a[0] == "id" && name != "made" {
			return "keep ids"
		}
		edit(changeset.NewSetAttribute(id, a[0], a[1]))
		return a[0] + "=" + a[1] + " on " + name
	case 3:
		text := []string{"", "x", "changed words", "a much longer piece of text that has to wrap over lines in the page"}[c.r.IntN(4)]
		if node.Tag() == "input" || node.Tag() == "select" || node.Tag() == "canvas" || node.Tag() == "table" || node.Tag() == "tr" {
			return "no text"
		}
		if err := d.SetTextContent(id, text); err != nil {
			panic(err)
		}
		return "text " + text + " in " + name
	case 4: // a new element, at the front or the end
		switch node.Tag() {
		case "input", "select", "table", "tr", "canvas", "option":
			return "no child"
		}
		c.next = d.NewID()
		text := d.NewID()
		tag := []string{"li", "div", "span", "button", "b"}[c.r.IntN(5)]
		var ref changeset.NodeID
		if kids := node.Children(); len(kids) > 0 && c.r.IntN(2) == 0 {
			ref = kids[0].ID()
		}
		insert := changeset.NewInsert(id, c.next, ref)
		edit(changeset.NewCreateElement(c.next, tag), changeset.NewCreateText(text, fmt.Sprint("new ", int(c.next))),
			changeset.NewInsert(c.next, text, 0), insert)
		c.made = append(c.made, c.next)
		return "insert " + tag + " into " + name
	case 5:
		if c.r.IntN(3) > 0 && len(c.made) == 0 {
			return "nothing made"
		}
		if len(c.made) > 0 && c.r.IntN(4) > 0 {
			i := c.r.IntN(len(c.made))
			id = c.made[i]
			c.made = slices.Delete(c.made, i, i+1)
			name = "made"
			if d.Ref().Node(id) == nil {
				return "gone already"
			}
		}
		edit(changeset.NewRemove(id))
		return "remove " + name
	case 6:
		to, target := c.element()
		switch d.Ref().Node(to).Tag() {
		case "input", "select", "table", "tr", "canvas", "option":
			return "no child"
		}
		if d.Contains(id, to) {
			return "cannot move"
		}
		edit(changeset.NewMove(to, id, 0))
		return "move " + name + " into " + target
	case 7:
		for _, a := range []a11y.Action{a11y.ActionPress, a11y.ActionFocus} {
			if w.performAction(a11y.NodeID(id), a, a11y.ActionArgs{}) {
				return fmt.Sprint(a, " ", name)
			}
		}
		return "nothing to do"
	case 8:
		p := d.Page()
		if c.r.IntN(2) == 0 {
			sc, ok := d.Find("#sc")
			if ok {
				p.ScrollTo(d.PageID(sc), 0, float64(c.r.IntN(60)))
			}
		} else {
			p.ScrollTo(p.ScrollingElement(), 0, float64(c.r.IntN(200)))
		}
		d.MarkDirty()
		return "scroll"
	case 9:
		field, ok := d.Find("#in")
		if !ok {
			return "no field"
		}
		w.performAction(a11y.NodeID(field), a11y.ActionSetValue, a11y.ActionArgs{Text: fmt.Sprint("typed ", c.r.IntN(9))})
		w.performAction(a11y.NodeID(field), a11y.ActionSetSelection, a11y.ActionArgs{Start: 1, End: 1 + c.r.IntN(3)})
		return "type"
	case 10:
		if host, ok := d.Find("#ce"); ok {
			w.performAction(a11y.NodeID(host), a11y.ActionSetValue, a11y.ActionArgs{Text: fmt.Sprint("note ", c.r.IntN(9))})
		}
		return "edit the host"
	case 11:
		dlg, ok := d.Find("#dlg")
		if !ok || d.Ref().Node(dlg).Tag() != "dialog" {
			return "no dialog"
		}
		if _, open := d.Ref().Node(dlg).Attr("open"); open {
			edit()
			_ = d.Page().CloseDialog(d.PageID(dlg))
		} else if c.r.IntN(2) == 0 {
			_ = d.Page().ShowModal(d.PageID(dlg))
		} else {
			_ = d.Page().ShowDialog(d.PageID(dlg))
		}
		d.MarkDirty()
		return "dialog"
	case 12:
		if pop, ok := d.Find("#pop"); ok {
			_, _ = d.Page().TogglePopover(d.PageID(pop))
			d.MarkDirty()
		}
		return "popover"
	default:
		w.SetZoom(1 + float64(c.r.IntN(3))*0.25)
		return "resize"
	}
}

// split takes a node's numbers out of it, so that they can be compared with a
// tolerance and the rest exactly.
func split(s *snapshot, id a11y.NodeID) (a11y.Node, []float64) {
	n, _ := s.node(id)
	at := []float64{n.Bounds.X, n.Bounds.Y, n.Bounds.Width, n.Bounds.Height}
	n.Bounds = a11y.Rect{}
	lines := slices.Clone(n.Lines)
	for i, l := range lines {
		at = append(at, l.Bounds.X, l.Bounds.Y, l.Bounds.Width, l.Bounds.Height)
		at = append(at, l.Edges...)
		lines[i] = a11y.TextLine{Start: l.Start, End: l.End}
	}
	n.Lines = lines
	if len(n.Children) == 0 {
		n.Children = nil
	}
	if len(n.Actions) == 0 {
		n.Actions = nil
	}
	if len(n.Attributes) == 0 {
		n.Attributes = nil
	}
	return n, at
}

func differences(kept, fresh *snapshot) string {
	var out []string
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.05 }
	for id := range fresh.nodes {
		n, at := split(fresh, id)
		if _, ok := kept.nodes[id]; !ok {
			out = append(out, fmt.Sprintf("missing %d %+v", id, n))
			continue
		}
		o, was := split(kept, id)
		if !reflect.DeepEqual(o, n) || !slices.EqualFunc(was, at, near) {
			out = append(out, fmt.Sprintf("node %d\n kept  %+v %v\n fresh %+v %v", id, o, was, n, at))
		}
	}
	for id, n := range kept.nodes {
		if _, ok := fresh.nodes[id]; !ok {
			out = append(out, fmt.Sprintf("left over %d %+v", id, n))
		}
	}
	if kept.focus != fresh.focus {
		out = append(out, fmt.Sprintf("focus %d, fresh %d", kept.focus, fresh.focus))
	}
	if !slices.Equal(kept.live, fresh.live) {
		out = append(out, fmt.Sprintf("live %v, fresh %v", kept.live, fresh.live))
	}
	slices.Sort(out)
	return strings.Join(out[:min(len(out), 4)], "\n")
}

func copyOf(s *snapshot) *snapshot {
	c := &snapshot{root: s.root, focus: s.focus, nodes: map[a11y.NodeID]a11y.Node{}}
	for id, n := range s.nodes {
		c.nodes[id] = n
	}
	return c
}

func eventList(n []a11y.Notification) string {
	var out []string
	for _, e := range n {
		if e.Kind != a11y.NotifyLiveRegion && !(e.Kind == a11y.NotifyText && e.Offset >= 0) {
			out = append(out, fmt.Sprintf("%s %d", e.Kind, e.Node))
		}
	}
	return strings.Join(out, "; ")
}

// After any run of changes the kept tree is the one a fresh build makes, and
// what is told is the difference between the two.
func TestKeptTreeEqualsFreshOne(t *testing.T) {
	seeds, steps := 60, 80
	if testing.Short() {
		seeds = 12
	}
	for seed := range seeds {
		w, b, step := screenReader(t, changingPage)
		c := &changer{w: w, r: rand.New(rand.NewPCG(uint64(seed), 7))}
		if d := differences(w.prov.get(), w.buildSnapshot()); d != "" {
			t.Fatalf("seed %d, at first:\n%s", seed, d)
		}
		var done []string
		for i := range steps {
			old := copyOf(w.prov.get())
			b.told = nil
			done = append(done, c.change(step))
			step()
			fresh := w.buildSnapshot()
			if d := differences(w.prov.get(), fresh); d != "" {
				t.Fatalf("seed %d step %d, after %q:\n%s", seed, i, done[max(0, len(done)-6):], d)
			}
			if got, want := eventList(b.told), eventList(changesBetween(old, fresh)); got != want {
				t.Fatalf("seed %d step %d, after %q:\ntold %s\nwant %s", seed, i, done[max(0, len(done)-3):], got, want)
			}
		}
		w.app.Close()
	}
}

// One change in a long list reads and assembles only what is around it.
func TestOneChangeAssemblesLittle(t *testing.T) {
	var html strings.Builder
	html.WriteString(`<body><ul id="list">`)
	for i := range 200 {
		fmt.Fprintf(&html, `<li id="r%d">row <b>%d</b> of <a href="#">many</a></li>`, i, i)
	}
	w, b, step := screenReader(t, html.String())
	if err := w.doc.SetTextContent(changesetID(w, "#r100 b"), "changed"); err != nil {
		t.Fatal(err)
	}
	step()
	if n := len(w.ax.assembled); n == 0 || n > 6 {
		t.Errorf("%d nodes were assembled for one row", n)
	}
	if got := eventList(b.told); strings.Count(got, ";") > 3 || got == "" {
		t.Errorf("told %q", got)
	}
}
