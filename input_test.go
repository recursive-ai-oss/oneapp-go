package oneapp

import (
	"context"
	"slices"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

const inputHTML = `<body><input id="in"><button id="b" style="color:red">Go</button></body>`

func inputWindow(t *testing.T) (*App, *Window) {
	t.Helper()
	app, err := New(WithHeadless(true), WithID("org.example.input"), WithSize(300, 200), WithHTML(inputHTML))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Step(ctx, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	return app, app.Main()
}

// A typed character reaches a text input once: the key and the text the layout
// made for it are one keystroke.
func TestTypedCharacterInsertedOnce(t *testing.T) {
	_, w := inputWindow(t)
	id, _ := w.doc.Find("#in")
	w.doc.Page().Focus(w.doc.PageID(id), onerender.FocusOptions{})
	{
		for _, r := range "ab" {
			k := keys.KeyA
			if r == 'b' {
				k = keys.KeyB
			}
			w.handle(event.Key{Key: k, Down: true})
			w.handle(event.Text{Text: string(r)})
			w.handle(event.Key{Key: k})
		}
	}
	st, _ := w.doc.Page().State(w.doc.PageID(id))
	if st.Value != "ab" {
		t.Fatalf("value %q, want %q", st.Value, "ab")
	}
}

// The query verb reports the inline style as the style attribute.
func TestDescribeReportsInlineStyle(t *testing.T) {
	_, w := inputWindow(t)
	id, _ := w.doc.Find("#b")
	_ = w.doc.SetStyle(id, "background", "blue")
	n, _ := w.doc.Ref().Query("#b")
	got := w.describe(n)["attributes"].(map[string]string)["style"]
	if got != "color:red; background: blue;" {
		t.Fatalf("style %q", got)
	}
}

// A button exposes the press action alone; a text field exposes focus and what
// edits it, never press.
func TestPressRolesExposeOnlyPress(t *testing.T) {
	_, w := inputWindow(t)
	s := w.buildSnapshot()
	seen := map[a11y.Role][]a11y.Action{}
	for _, n := range s.nodes {
		seen[n.Role] = n.Actions
	}
	if got := seen[a11y.RoleButton]; len(got) != 1 || got[0] != a11y.ActionPress {
		t.Fatalf("button actions %v, want [press]", got)
	}
	want := []a11y.Action{a11y.ActionFocus, a11y.ActionSetSelection, a11y.ActionSetValue}
	if got := seen[a11y.RoleTextField]; !slices.Equal(got, want) {
		t.Fatalf("text field actions %v, want %v", got, want)
	}
}

// The accessibility tree shows what was typed into a text field, though the
// reference document never saw the value.
func TestTypedTextReachesAccessibilityTree(t *testing.T) {
	_, w := inputWindow(t)
	id, _ := w.doc.Find("#in")
	w.doc.Page().Focus(w.doc.PageID(id), onerender.FocusOptions{})
	w.handle(event.Key{Key: keys.KeyA, Down: true})
	w.handle(event.Text{Text: "a"})
	w.handle(event.Key{Key: keys.KeyA})
	for _, n := range w.buildSnapshot().nodes {
		if n.Role == a11y.RoleTextField {
			if n.Text != "a" {
				t.Fatalf("text field text %q, want %q", n.Text, "a")
			}
			return
		}
	}
	t.Fatal("no text field in the tree")
}

// Ctrl+A in a text input selects its whole text, so the next typed character replaces it.
func TestCtrlASelectsAll(t *testing.T) {
	_, w := inputWindow(t)
	id, _ := w.doc.Find("#in")
	w.doc.Page().Focus(w.doc.PageID(id), onerender.FocusOptions{})
	w.handle(event.Text{Text: "hello"})
	w.handle(event.Key{Key: keys.KeyLeftControl, Down: true, Modifiers: keys.Control})
	w.handle(event.Key{Key: keys.KeyA, Down: true, Modifiers: keys.Control})
	w.handle(event.Text{Text: "\x01"})
	w.handle(event.Key{Key: keys.KeyA, Modifiers: keys.Control})
	w.handle(event.Key{Key: keys.KeyLeftControl})
	w.handle(event.Key{Key: keys.KeyX, Down: true})
	w.handle(event.Text{Text: "x"})
	w.handle(event.Key{Key: keys.KeyX})
	st, _ := w.doc.Page().State(w.doc.PageID(id))
	if st.Value != "x" {
		t.Fatalf("value %q, want %q", st.Value, "x")
	}
}
