package oneapp

import (
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
)

// outline is the tree as a screen reader reads it through, one line a node.
func outline(w *Window) string {
	s := w.buildSnapshot()
	var out []string
	var walk func(id a11y.NodeID, depth int)
	walk = func(id a11y.NodeID, depth int) {
		n := s.nodes[id]
		if id != s.root {
			said := n.Name
			if said == "" {
				said = n.Text
			}
			out = append(out, strings.Repeat(" ", depth-1)+strings.TrimSpace(n.Role.String()+" "+said))
		}
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	walk(s.root, 0)
	return strings.Join(out, "\n")
}

// Every visible text is read once, in order.
func TestPlainTextIsRead(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<style>.gone{display:none} .veiled{visibility:hidden} .q::before{content:"Note: "}</style><body>
<div>Total: <b>$5</b> <span>today</span></div>
<div>See <a href="#a">the manual</a> first.</div>
<p>Or <a href="#b">ask</a> us</p>
<p>plain <span class="gone">not this</span><em>words</em></p>
<div aria-hidden="true">decoration</div><div hidden>hidden</div><div class="gone"><button>nor this</button>no</div>
<div class="veiled">veiled</div><button class="veiled">veiled button</button>
<div class="veiled"><button style="visibility:visible">seen</button></div>
<button><span>Save</span></button>
<label><input type="checkbox"> Accept</label>
<fieldset aria-label="Size"><span>Size</span><span style="display:block">in cm</span></fieldset>
<ul><li>apple</li></ul>
<table><tr><td>alone</td><td>cost <button>edit</button></td></tr></table>
<div class="q">read this</div>
<div style="position:absolute;left:-9999px">for readers only</div>
<div style="white-space:pre">a  b
c</div>`))
	want := []string{
		"StaticText Total: $5 today",
		"StaticText See", "Link the manual", "StaticText first.",
		"Paragraph", " StaticText Or", " Link ask", " StaticText us",
		"Paragraph plain words",
		"Button seen",
		"Button Save",
		"CheckBox Accept",
		"Group Size", " StaticText in cm",
		"List", " ListItem", "  StaticText apple",
		"Table", " Generic", "  Row alone cost edit", "   Cell alone", "   Cell cost edit", "    StaticText cost", "    Button edit",
		"StaticText Note: read this",
		"StaticText for readers only",
		"StaticText a  b\nc",
	}
	if got := outline(w); got != strings.Join(want, "\n") {
		t.Errorf("read:\n%s", got)
	}
}

type idleBridge struct{ toldBridge }

func (*idleBridge) Active() bool { return false }

// With nothing asking, no tree is built; once asked, it is.
func TestNoTreeUntilAsked(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body><p id="p">one</p>`))
	b := &idleBridge{}
	w.bridge, w.prov = b, &provider{}
	if err := w.doc.SetTextContent(changesetID(w, "#p"), "two"); err != nil {
		t.Fatal(err)
	}
	step()
	if w.prov.get() != nil || b.told != nil {
		t.Fatalf("a tree was built for nobody: %v", b.told)
	}
	w.a11yActivated(w.prov, true)
	if !strings.Contains(outline(w), "two") || w.prov.get() == nil {
		t.Error("no tree once asked")
	}
	w.a11yActivated(w.prov, false)
	if w.prov.get() != nil {
		t.Error("the tree was kept")
	}
}

// A wrapped text says where its lines and characters are.
func TestTextLinesAndCharacterPlaces(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body style="margin:0;font:16px/20px monospace"><div style="width:12ch;text-transform:uppercase">alpha <b>beta</b> gamma
   delta</div><h1>Head</h1>`))
	var text, head a11y.Node
	s := w.buildSnapshot()
	for id := range s.nodes {
		switch n, _ := s.node(id); n.Role {
		case a11y.RoleStaticText:
			text = n
		case a11y.RoleHeading:
			head = n
		}
	}
	var lines []string
	for _, l := range text.Lines {
		lines = append(lines, string([]rune(text.Text)[l.Start:l.End]))
		if len(l.Edges) != l.End-l.Start+1 || !slices.IsSorted(l.Edges) || l.Edges[0] != 0 {
			t.Errorf("edges of %d..%d: %v", l.Start, l.End, l.Edges)
		}
	}
	if want := []string{"alpha beta ", "gamma delta"}; !slices.Equal(lines, want) {
		t.Fatalf("lines %q, want %q", lines, want)
	}
	l := text.Lines[1]
	ch := l.Edges[1] - l.Edges[0]
	if l.Bounds.Y < 20 || l.Bounds.Y > 23 || ch < 6 || ch > 12 || l.Edges[5] < 4.9*ch || l.Edges[5] > 5.1*ch {
		t.Errorf("second line %+v", l)
	}
	if len(head.Lines) != 1 || head.Lines[0].End != 4 {
		t.Errorf("heading lines %+v", head.Lines)
	}
}

// Fields and editing hosts say where their lines and characters are.
func TestFieldLinesAndCharacterPlaces(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body style="margin:0;font:16px/20px monospace">
<input id="in" value="hello" style="font:inherit"><br>
<textarea id="ta" rows="8" style="font:inherit;width:14ch">alpha beta gamma

delta</textarea>
<div id="ce" contenteditable="true"><div>one</div><div>two</div></div>`))
	for sel, want := range map[string][]string{
		"#in": {"hello"},
		"#ta": {"alpha beta ", "gamma\n", "\n", "delta"},
		"#ce": {"one", "two"},
	} {
		s := w.buildSnapshot()
		n, _ := s.node(a11y.NodeID(changesetID(w, sel)))
		var lines []string
		below := n.Bounds.Y - 1
		for _, l := range n.Lines {
			lines = append(lines, string([]rune(n.Text)[l.Start:l.End]))
			if l.Bounds.Y <= below || l.Bounds.Y+l.Bounds.Height > n.Bounds.Y+n.Bounds.Height+1 ||
				len(l.Edges) != l.End-l.Start+1 || !slices.IsSorted(l.Edges) || l.Edges[0] < n.Bounds.X {
				t.Errorf("%s: line %+v in %+v", sel, l, n.Bounds)
			}
			below = l.Bounds.Y
		}
		if !slices.Equal(lines, want) {
			t.Errorf("%s: lines %q of %q, want %q", sel, lines, n.Text, want)
		}
	}
}
