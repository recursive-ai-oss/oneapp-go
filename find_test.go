package oneapp

import (
	"testing"

	"recursiveai.org/go/onerender"
)

func TestFindFromTheProgram(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body><p>ab ab <span style="user-select:none">x</span></p>`))
	if w.FindNext() || w.Find().Open {
		t.Fatal("a closed bar moved")
	}
	w.SetFindQuery("ab")
	if s := w.Find(); s != (FindState{Open: true, Query: "ab", Count: 2}) {
		t.Fatalf("%+v", s)
	}
	if !w.FindPrevious() || w.Find().Active != 1 {
		t.Fatalf("previous: %+v", w.Find())
	}
	if got := w.SelectedText(); got != "ab" {
		t.Fatalf("selected %q", got)
	}
	w.CloseFind()
	step()
	if s := w.Find(); s != (FindState{Active: -1}) {
		t.Fatalf("closed: %+v", s)
	}
}

func TestNotifyLanguageChanged(t *testing.T) {
	app, w, step := stepped(t, WithHTML(`<p>x</p>`))
	heard := 0
	w.doc.Page().AddEventListener(onerender.NodeWindow, "languagechange", func(*onerender.Event) { heard++ }, onerender.ListenerOptions{})
	app.NotifyLanguageChanged()
	step()
	if heard != 1 {
		t.Fatalf("heard %d times", heard)
	}
}
