package oneapp

import "testing"

// The engine opens and closes a details element from its summary; the window
// makes the attribute change it asks for.
func TestSummaryClickTogglesDetails(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body style="margin:0"><details id=d><summary id=s>More</summary><p>text</p></details>`))
	open := func() bool {
		n, err := w.doc.Ref().Query("#d")
		if err != nil || n == nil {
			t.Fatal("no details element", err)
		}
		_, ok := n.Attributes()["open"]
		return ok
	}
	for _, want := range []bool{true, false} {
		r, ok := w.boundsOf("#s")
		if !ok {
			t.Fatal("no summary")
		}
		w.click(float64(r.X+r.Width/2), float64(r.Y+r.Height/2))
		step()
		if open() != want {
			t.Fatalf("open = %v after the click, want %v", !want, want)
		}
	}
}
