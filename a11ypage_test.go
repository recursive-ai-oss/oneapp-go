package oneapp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneui/changeset"
)

// A screen reader follows the option a combobox names while arrowing.
func TestActiveDescendantIsTheFocus(t *testing.T) {
	w, b, step := screenReader(t, `<body><input id="c" role="combobox" aria-label="fruit" aria-controls="l">
<div role="listbox" id="l"><div role="option" id="a">Apple</div><div role="option" id="p">Pear</div></div>`)
	c := axNode(t, w, "#c")
	act(w, step, c, a11y.ActionFocus, a11y.ActionArgs{})
	for _, sel := range []string{"#a", "#p"} {
		b.told = nil
		if err := w.doc.SetAttribute(w.doc.ActiveElement(), "aria-activedescendant", sel[1:]); err != nil {
			t.Fatal(err)
		}
		step()
		s := w.prov.get()
		want := axNode(t, w, sel)
		if s.focus != want.ID || !s.nodes[want.ID].States.Has(a11y.StateFocused) || s.nodes[c.ID].States.Has(a11y.StateFocused) {
			t.Errorf("%s: focus is %d", sel, s.focus)
		}
		if got := told(b, want.ID); !strings.Contains(got, "focus") {
			t.Errorf("%s was told %q", sel, got)
		}
	}
}

func relations(w *Window, n a11y.Node) string {
	s := w.buildSnapshot()
	var out []string
	for _, r := range n.Relations {
		for _, id := range r.Targets {
			out = append(out, fmt.Sprintf("%d:%s", r.Kind, s.nodes[id].Text))
		}
	}
	return strings.Join(out, ",")
}

func TestWhatThePageSaysIsCarried(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body lang="de"><label for="in">Name</label><input id="in" aria-invalid="true" aria-errormessage="err" aria-describedby="help">
<div id="err">Too short</div><div id="help">Your full name</div>
<button id="b" lang="en-GB" aria-keyshortcuts="Alt+S" aria-roledescription="saver" aria-current="page" aria-haspopup="menu">Save</button>
<ul><li id="one">a</li><li id="two">b</li></ul>
<div role="listbox" aria-multiselectable="true" id="lb"><div role="option" id="far" aria-posinset="40" aria-setsize="90">x</div></div>
<div role="tree"><div role="treeitem" aria-label="top"><div role="group"><div role="treeitem" id="leaf">leaf</div></div></div></div>
<table id="t"><caption>Prices</caption><tr><td>1</td></tr></table>`))
	in := axNode(t, w, "#in")
	if got, want := relations(w, in), "1:Name,2:Your full name,4:Too short"; got != want {
		t.Errorf("field relations %q, want %q", got, want)
	}
	if got := relations(w, axNode(t, w, "#t")); got != "1:Prices" {
		t.Errorf("table relations %q", got)
	}
	btn := axNode(t, w, "#b")
	got := []string{btn.Language, btn.Shortcut, btn.RoleDescription, btn.Current, strconv.FormatBool(btn.States.Has(a11y.StateHasPopup)), in.Language}
	if want := []string{"en-GB", "Alt+S", "saver", "page", "true", "de"}; !slices.Equal(got, want) {
		t.Errorf("button says %q, want %q", got, want)
	}
	for sel, want := range map[string][2]int{"#two": {2, 2}, "#far": {40, 90}, "#leaf": {1, 1}} {
		if n := axNode(t, w, sel); n.PosInSet != want[0] || n.SetSize != want[1] {
			t.Errorf("%s is %d of %d, want %v", sel, n.PosInSet, n.SetSize, want)
		}
	}
	if n := axNode(t, w, "#leaf"); n.Level != 2 {
		t.Errorf("leaf level %d", n.Level)
	}
	if n := axNode(t, w, "#lb"); !n.States.Has(a11y.StateVertical) || n.Attributes["multiselectable"] != "true" {
		t.Errorf("listbox %v %v", n.States.Names(), n.Attributes)
	}
	if n := axNode(t, w, "#one"); len(n.Children) != 1 || w.buildSnapshot().nodes[n.Children[0]].Text != "a" || slices.Contains(n.Actions, a11y.ActionScrollIntoView) {
		t.Errorf("item %v %v", n.Children, n.Actions)
	}
}

// What is closed is not there, and a dialog shown as modal hides the rest.
func TestClosedContentAndNativeModalDialog(t *testing.T) {
	w, _, step := screenReader(t, `<body><button id="open" commandfor="d" command="show-modal">open</button>
<details><summary>more</summary><p>tucked away</p></details><dialog id="d" aria-label="ask"><button>done</button></dialog>
<div role="slider" id="s" aria-label="s" aria-valuenow="2" aria-valuetext="two"></div>`)
	names := func() string {
		var out []string
		for _, n := range w.buildSnapshot().nodes {
			if n.Role == a11y.RoleButton || n.Role == a11y.RoleParagraph || n.Role == a11y.RoleDialog {
				out = append(out, n.Name)
			}
		}
		slices.Sort(out)
		return strings.Join(out, ",")
	}
	if got := names(); got != "more,open" {
		t.Errorf("closed: %q", got)
	}
	if got := axNode(t, w, "#s").Attributes["valuetext"]; got != "two" {
		t.Errorf("value text %q", got)
	}
	act(w, step, axNode(t, w, "#open"), a11y.ActionPress, a11y.ActionArgs{})
	if got := names(); got != "ask,done" {
		t.Errorf("open: %q", got)
	}
	if n := axNode(t, w, "#d"); !n.States.Has(a11y.StateModal) {
		t.Errorf("dialog states %v", n.States.Names())
	}
}

// Only what is inside something that scrolls can be asked into view.
func TestScrollIntoViewIsOfferedWhereSomethingScrolls(t *testing.T) {
	w, _, step := screenReader(t, `<body><div style="height:100px;overflow:auto"><div style="height:900px"></div><button id="low">low</button></div><button id="out">out</button>`)
	low := axNode(t, w, "#low")
	if !low.HasAction(a11y.ActionScrollIntoView) || slices.Contains(axNode(t, w, "#out").Actions, a11y.ActionScrollIntoView) {
		t.Fatalf("actions %v and %v", low.Actions, axNode(t, w, "#out").Actions)
	}
	if !act(w, step, low, a11y.ActionScrollIntoView, a11y.ActionArgs{}) || axNode(t, w, "#low").Bounds.Y >= low.Bounds.Y {
		t.Errorf("it did not move from %v", low.Bounds)
	}
}

// An editing host tells its caret and selection, takes a selection, and keeps
// its formatting when a client edits its text.
func TestEditingHostSelectionAndTyping(t *testing.T) {
	w, b, step := screenReader(t, `<body><div id="ce" contenteditable="true">one <b id="bold">two</b> three</div>`)
	ce := axNode(t, w, "#ce")
	if !ce.HasAction(a11y.ActionSetSelection) || !act(w, step, ce, a11y.ActionSetSelection, a11y.ActionArgs{Start: 4, End: 7}) {
		t.Fatalf("selection refused: %v", ce.Actions)
	}
	if got := axNode(t, w, "#ce"); got.SelectionStart != 4 || got.SelectionEnd != 7 {
		t.Errorf("selection %d..%d", got.SelectionStart, got.SelectionEnd)
	}
	if got := told(b, ce.ID); !strings.Contains(got, "selection") {
		t.Errorf("told %q", got)
	}
	if !act(w, step, ce, a11y.ActionSetValue, a11y.ActionArgs{Text: "one two four"}) {
		t.Fatal("set value refused")
	}
	if got := axNode(t, w, "#ce").Text; got != "one two four" {
		t.Errorf("text %q", got)
	}
	if text, ok := w.doc.LiveText(changesetID(w, "#bold")); !ok || text != "two" {
		t.Errorf("the bold word is %q, %v", text, ok)
	}
}

func TestRangeValueIsSet(t *testing.T) {
	w, _, step := screenReader(t, `<body><input id="r" type="range" min="0" max="10" value="5" aria-label="r">`)
	r := axNode(t, w, "#r")
	if !r.HasAction(a11y.ActionSetValue) || !act(w, step, r, a11y.ActionSetValue, a11y.ActionArgs{Number: 8, HasNumber: true}) {
		t.Fatalf("actions %v", r.Actions)
	}
	if got := axNode(t, w, "#r"); got.Range.Value != 8 {
		t.Errorf("value %v", got.Range.Value)
	}
}

func TestFindBarIsInTheTree(t *testing.T) {
	w, b, step := screenReader(t, `<body><p>cat and cat</p>`)
	w.openFind()
	step()
	s := w.prov.get()
	if s.focus != findInputNode || s.nodes[findBarNode].Role != a11y.RoleSearch {
		t.Fatalf("focus %d, bar %+v", s.focus, s.nodes[findBarNode])
	}
	b.told = nil
	if !w.performAction(findInputNode, a11y.ActionSetValue, a11y.ActionArgs{Text: "cat"}) {
		t.Fatal("set value refused")
	}
	step()
	if !slices.ContainsFunc(b.told, func(n a11y.Notification) bool { return n.Kind == a11y.NotifyLiveRegion && n.Text == "1 of 2" }) {
		t.Errorf("told %+v", b.told)
	}
	if !w.performAction(findCloseNode, a11y.ActionPress, a11y.ActionArgs{}) {
		t.Fatal("close refused")
	}
	step()
	if _, ok := w.prov.get().nodes[findBarNode]; ok {
		t.Error("the closed bar is still there")
	}
}

func changesetID(w *Window, sel string) changeset.NodeID {
	id, _ := w.doc.Find(sel)
	return id
}

// A disclosure's summary says what it is, for the systems that have a role for
// it, and whether it is open.
func TestSummaryIsTagged(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<details><summary id="s">more</summary><p>x</p></details><button id="b">b</button>`))
	if n := axNode(t, w, "#s"); n.Role != a11y.RoleButton || n.Attributes["tag"] != "summary" || !n.States.Has(a11y.StateExpandable) {
		t.Errorf("summary %+v", n)
	}
	if n := axNode(t, w, "#b"); n.Attributes["tag"] != "" {
		t.Errorf("button %+v", n)
	}
}

// A combo box that is typed into holds its text and says what it is while
// empty; a drop-down list does not.
func TestTypedComboBoxIsAField(t *testing.T) {
	w, _, _ := screenReader(t, `<body><input id="e" role="combobox" aria-label="empty"><input id="f" role="combobox" aria-label="filled" value="Ap"><select id="s" aria-label="list"><option>one</option></select>`)
	if n := axNode(t, w, "#e"); n.Role != a11y.RoleComboBox || n.Attributes["tag"] != "input" || n.Text != "" {
		t.Errorf("empty: %v %q %v", n.Role, n.Text, n.Attributes)
	}
	if n := axNode(t, w, "#f"); n.Text != "Ap" || !slices.Contains(n.Actions, a11y.ActionSetValue) {
		t.Errorf("filled: %q %v", n.Text, n.Actions)
	}
	if n := axNode(t, w, "#s"); n.Attributes["tag"] != "" || n.Text != "" {
		t.Errorf("list: %q %v", n.Text, n.Attributes)
	}
}
