package native

import (
	"strings"
	"testing"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

func TestSetTextContentTwiceBehindAnEvent(t *testing.T) {
	d, err := New(Options{HTML: `<body><p id="p"></p></body>`})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := d.Find("#p")
	if err := d.Guard(func() {
		d.SetTextContent(p, "one")
		d.SetTextContent(p, "one two")
	}); err != nil {
		t.Fatal(err)
	}
	if got := d.Ref().Node(p).TextContent(); got != "one two" {
		t.Fatalf("text %q", got)
	}
}

func TestEditElsewhereKeepsAHostsTypedText(t *testing.T) {
	for _, html := range []string{
		`<body><div id="r" contenteditable="true"></div><pre id="p"></pre></body>`,
		`<body><style>#r{display:block;min-height:32px}</style><input><div id="r" contenteditable="true"></div><pre id="p"></pre></body>`,
	} {
		d, err := New(Options{HTML: html})
		if err != nil {
			t.Fatal(err)
		}
		p, _ := d.Find("#p")
		r, _ := d.Find("#r")
		if !d.Page().Focus(d.PageID(r), onerender.FocusOptions{}) {
			t.Fatal("no focus")
		}
		d.Text("z")
		for i, s := range []string{"one", "one two"} {
			if err := d.SetTextContent(p, s); err != nil {
				t.Fatal(err)
			}
			tree := d.Page().Tree()
			var text string
			for c := range tree.Children(d.PageID(r)) {
				text += tree.Text(c)
			}
			if text != "z" || d.Page().Focused() != d.PageID(r) {
				t.Errorf("%s: edit %d: host text %q, focused %v", html, i, text, d.Page().Focused() == d.PageID(r))
			}
		}
	}
}

func TestAnEmptiedPreeditEndsOnlyWhenNothingFollows(t *testing.T) {
	d, err := New(Options{HTML: `<body><input id="i"></body>`})
	if err != nil {
		t.Fatal(err)
	}
	i, _ := d.Find("#i")
	var log []string
	for _, typ := range []string{"compositionupdate", "compositionend"} {
		d.Page().AddEventListener(d.PageID(i), typ, func(e *onerender.Event) { log = append(log, e.Type+":"+e.Data) }, onerender.ListenerOptions{})
	}
	d.Page().Focus(d.PageID(i), onerender.FocusOptions{})
	d.Composition("n", 1)
	d.Composition("", 0) // the protocol's clear before each new string
	d.Composition("ni", 2)
	d.Composition("", 0)
	d.EndComposition() // given up
	if got, want := strings.Join(log, " "), "compositionupdate:n compositionupdate:ni compositionupdate: compositionend:"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
	if st, _ := d.Page().State(d.PageID(i)); st.Value != "" {
		t.Fatalf("value %q", st.Value)
	}
}

// The change-set protocol lets a node be made in one set and inserted in a
// later one, as a reloaded template does.
func TestNodeInsertedByALaterSet(t *testing.T) {
	d, err := New(Options{HTML: `<body><p id="p">one</p></body>`})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := d.Find("#p")
	old := d.Ref().Node(p).Children()[0].ID()
	before, _ := d.BoundingClientRect(p)
	for _, c := range []changeset.Change{
		{Kind: changeset.Remove, Node: old},
		{Kind: changeset.CreateText, Node: 500, Value: "two"},
		{Kind: changeset.Insert, Node: p, Other: 500},
	} {
		if err := d.Edit(c); err != nil {
			t.Fatal(err)
		}
	}
	if after, _ := d.BoundingClientRect(p); before.H == 0 || after.H != before.H {
		t.Fatalf("height %v, then %v", before.H, after.H)
	}
}
