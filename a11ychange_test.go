package oneapp

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneui/changeset"
)

type toldBridge struct{ told []a11y.Notification }

func (b *toldBridge) Notify(n a11y.Notification) { b.told = append(b.told, n) }
func (b *toldBridge) Active() bool               { return true }
func (b *toldBridge) Close() error               { return nil }
func (b *toldBridge) Err() error                 { return nil }

// screenReader attaches a recording bridge to a headless window.
func screenReader(t *testing.T, html string) (*Window, *toldBridge, func()) {
	_, w, step := stepped(t, WithHTML(html))
	b := &toldBridge{}
	w.bridge, w.prov = b, &provider{}
	w.a11yActivated(w.prov, true)
	return w, b, step
}

// axNode returns the node of the element the selector names.
func axNode(t *testing.T, w *Window, sel string) a11y.Node {
	t.Helper()
	n, err := w.find(sel, 0)
	if err != nil {
		t.Fatal(err)
	}
	node, ok := w.buildSnapshot().nodes[a11y.NodeID(n.ID())]
	if !ok {
		t.Fatalf("%s is not in the tree", sel)
	}
	return node
}

func act(w *Window, step func(), n a11y.Node, a a11y.Action, args a11y.ActionArgs) bool {
	ok := w.performAction(n.ID, a, args)
	step()
	return ok
}

func told(b *toldBridge, id a11y.NodeID) string {
	var kinds []string
	for _, n := range b.told {
		if n.Node == id {
			kinds = append(kinds, n.Kind.String())
		}
	}
	slices.Sort(kinds)
	return strings.Join(slices.Compact(kinds), " ")
}

// A screen reader acts on a page and hears what changed on the node it changed.
func TestChangesAreToldOnTheirNodes(t *testing.T) {
	w, b, step := screenReader(t, `<body><input id="box" type="checkbox" aria-label="box">
<input id="in" aria-label="in" value="ab">
<button id="bold" aria-pressed="false">bold</button><p role="status" id="st"></p>`)
	box := axNode(t, w, "#box")
	if !act(w, step, box, a11y.ActionPress, a11y.ActionArgs{}) {
		t.Fatal("press refused")
	}
	if got := told(b, box.ID); !strings.Contains(got, "states") || !strings.Contains(got, "focus") {
		t.Errorf("checkbox told %q", got)
	}
	if got := axNode(t, w, "#box").States; !got.Has(a11y.StateChecked | a11y.StateFocused) {
		t.Errorf("after the press the box is %v", got.Names())
	}
	// Tab moves the focus, and it is told.
	b.told = nil
	j := w.injector()
	j.Key(w.plat, keys.KeyTab, true)
	j.Key(w.plat, keys.KeyTab, false)
	step()
	if got := told(b, axNode(t, w, "#in").ID); !strings.Contains(got, "focus") {
		t.Errorf("after Tab the field was told %q", got)
	}

	in := axNode(t, w, "#in")
	if !in.HasAction(a11y.ActionSetValue) || !in.HasAction(a11y.ActionSetSelection) {
		t.Fatalf("field actions %v", in.Actions)
	}
	b.told = nil
	if !act(w, step, in, a11y.ActionSetValue, a11y.ActionArgs{Text: "a\U0001F600cd"}) {
		t.Fatal("set value refused")
	}
	if got := axNode(t, w, "#in"); got.Text != "a\U0001F600cd" || got.SelectionStart != 4 || got.SelectionEnd != 4 {
		t.Errorf("after typing: %q %d..%d", got.Text, got.SelectionStart, got.SelectionEnd)
	}
	if got := told(b, in.ID); !strings.Contains(got, "text") || !strings.Contains(got, "value") {
		t.Errorf("field told %q", got)
	}

	b.told = nil
	if !act(w, step, in, a11y.ActionSetSelection, a11y.ActionArgs{Start: 1, End: 3}) {
		t.Fatal("selection refused")
	}
	if got := axNode(t, w, "#in"); got.SelectionStart != 1 || got.SelectionEnd != 3 {
		t.Errorf("selection %d..%d", got.SelectionStart, got.SelectionEnd)
	}
	if got := told(b, in.ID); !strings.Contains(got, "selection") {
		t.Errorf("selecting told %q", got)
	}

	if !act(w, step, in, a11y.ActionSetValue, a11y.ActionArgs{}) || axNode(t, w, "#in").Text != "" {
		t.Errorf("emptying left %q", axNode(t, w, "#in").Text)
	}
}

// Text for screen readers alone paints nothing and is still announced.
func TestUnseenLiveRegionIsAnnounced(t *testing.T) {
	w, b, step := screenReader(t, `<body><div role="status" id="st" style="position:absolute;left:-9999px">ready</div><p>page</p>`)
	n, err := w.find("#st", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.doc.Apply(changeset.ChangeSet{Version: changeset.Version, Sequence: 1, Changes: []changeset.Change{
		{Kind: changeset.SetText, Node: n.Children()[0].ID(), Value: "saved"}}}); err != nil {
		t.Fatal(err)
	}
	drawn := w.frames
	step()
	if w.frames != drawn {
		t.Fatal("the change was painted, so this proves nothing")
	}
	if !slices.ContainsFunc(b.told, func(n a11y.Notification) bool { return n.Kind == a11y.NotifyLiveRegion && n.Text == "saved" }) {
		t.Errorf("told %+v", b.told)
	}
}

// A button below the fold is brought into view and pressed, and an option
// that takes no focus can be pressed.
func TestPressReachesTheElement(t *testing.T) {
	w, _, step := screenReader(t, `<body><div style="height:2000px"></div><input id="box" type="checkbox" aria-label="far">
<div role="listbox"><div role="option" id="o">one</div></div>`)
	box := axNode(t, w, "#box")
	if !act(w, step, box, a11y.ActionPress, a11y.ActionArgs{}) || !axNode(t, w, "#box").States.Has(a11y.StateChecked) {
		t.Errorf("the box below the fold was not pressed: %v", axNode(t, w, "#box").States.Names())
	}
	if o := axNode(t, w, "#o"); !o.HasAction(a11y.ActionPress) {
		t.Errorf("option actions %v", o.Actions)
	}
}

func TestModalDialogHidesThePageBehind(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body><button>behind</button><div role="dialog" aria-modal="true" aria-label="ask"><button>ok</button></div>`))
	var names []string
	for _, n := range w.buildSnapshot().nodes {
		if n.Role == a11y.RoleButton {
			names = append(names, n.Name)
		}
	}
	if !slices.Equal(names, []string{"ok"}) {
		t.Errorf("buttons %v", names)
	}
}

func TestTablePlaces(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body><table id="t" aria-rowcount="90"><tr aria-rowindex="41"><td rowspan="2" id="a">a</td><td colspan="2">b</td></tr>
<tr><td id="c">c</td></tr></table><table id="plain"><tr><td id="d">d</td></tr></table>`))
	at := func(sel string) string {
		n := axNode(t, w, sel)
		if n.Table == nil {
			return "none"
		}
		p := *n.Table
		return fmt.Sprint(p.RowCount, p.RowIndex, p.ColumnIndex, p.RowSpan, p.ColumnSpan)
	}
	for sel, want := range map[string]string{"#t": "90 -1 -1 -1 -1", "#a": "-1 40 0 2 1", "#c": "-1 41 1 1 1", "#d": "none"} {
		if got := at(sel); got != want {
			t.Errorf("%s: %s, want %s", sel, got, want)
		}
	}
}

// Windows and macOS clients step a slider and open what expands; a client
// types into an editing host.
func TestSliderExpanderAndEditingHost(t *testing.T) {
	defer func(os string) { a11yOS = os }(a11yOS)
	a11yOS = "darwin"
	w, b, step := screenReader(t, `<body><input id="r" type="range" min="0" max="10" value="5" aria-label="r">
<details><summary id="s">more</summary>inside</details><div id="ce" contenteditable="true">old words</div>`)
	r := axNode(t, w, "#r")
	if !r.HasAction(a11y.ActionIncrement) || !act(w, step, r, a11y.ActionIncrement, a11y.ActionArgs{}) {
		t.Fatalf("slider actions %v", r.Actions)
	}
	if got := axNode(t, w, "#r"); got.Range == nil || got.Range.Value != 6 || !strings.Contains(told(b, r.ID), "value") {
		t.Errorf("after a step: %+v, told %q", got.Range, told(b, r.ID))
	}
	s := axNode(t, w, "#s")
	if !s.HasAction(a11y.ActionExpand) || !act(w, step, s, a11y.ActionExpand, a11y.ActionArgs{}) {
		t.Fatalf("summary %v %v", s.Actions, s.States.Names())
	}
	if got := axNode(t, w, "#s"); !got.States.Has(a11y.StateExpanded) || !got.HasAction(a11y.ActionCollapse) {
		t.Errorf("summary after expanding: %v %v", got.States.Names(), got.Actions)
	}
	ce := axNode(t, w, "#ce")
	if !act(w, step, ce, a11y.ActionSetValue, a11y.ActionArgs{Text: "new"}) || axNode(t, w, "#ce").Text != "new" {
		t.Errorf("editing host holds %q, actions %v", axNode(t, w, "#ce").Text, ce.Actions)
	}
}
