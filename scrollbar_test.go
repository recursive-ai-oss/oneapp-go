package oneapp

import (
	"testing"

	"recursiveai.org/go/oneplatform/event"
)

func TestPressOnAScrollBarScrollsAndLeavesTheSelection(t *testing.T) {
	app, err := New(WithHeadless(true), WithSize(400, 300), WithScrollbars(ScrollbarsClassic), WithHTML(`<body style="margin:0"><p id="t">some words</p>
<div id="sc" style="position:absolute;left:20px;top:60px;width:220px;height:120px;overflow:auto"><div style="height:700px">x</div></div></body>`))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	w := app.Main()
	p := w.doc.Page()
	p.SelectAll()
	selected := p.SelectedText()
	sc, _ := w.doc.Find("#sc")
	id := w.doc.PageID(sc)
	press := func(y float32, move ...float32) {
		j := w.injector()
		j.PointerMove(w.plat, 232, y)
		j.PointerButton(w.plat, event.ButtonLeft, true)
		for _, m := range move {
			j.PointerMove(w.plat, 232, m)
		}
		j.PointerButton(w.plat, event.ButtonLeft, false)
		app.settle()
	}
	press(160) // the track below the thumb
	if _, y := p.ScrollOffset(id); y != 105 {
		t.Fatalf("after a press on the track: offset %v", y)
	}
	p.ScrollTo(id, 0, 0)
	w.repaint()
	app.settle()
	press(80, 120) // the thumb, dragged down
	if _, y := p.ScrollOffset(id); y < 300 {
		t.Fatalf("after dragging the thumb: offset %v", y)
	}
	if got := p.SelectedText(); got != selected || got == "" {
		t.Fatalf("selection %q, was %q", got, selected)
	}
}
