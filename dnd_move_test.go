package oneapp

import (
	"context"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

const moveHTML = `<body style="margin:0">
<input id="from" value="drag me away" style="display:block;width:200px;height:30px">
<input id="to" style="display:block;width:200px;height:30px">
<div id="no" style="height:30px">refuses</div></body>`

// startTextDrag selects "drag " in the first field and takes it out of the
// window, so that the system has it.
func startTextDrag(t *testing.T) (*App, *Window) {
	t.Helper()
	app, err := New(WithHeadless(true), WithID("org.example.move"), WithSize(300, 200), WithHTML(moveHTML))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	app.settle()
	w := app.Main()
	p := w.doc.Page()
	// The third box answers "move" and then takes the drop without using it.
	for _, typ := range []string{"dragover", "drop"} {
		p.AddEventListener(onerender.NodeWindow, typ, func(e *onerender.Event) {
			if p.Tag(e.Target) == "div" {
				e.PreventDefault()
				if e.Type == "drop" {
					e.DataTransfer.SetDropEffect("none")
				}
			}
		}, onerender.ListenerOptions{})
	}
	field := fieldID(t, w, "#from")
	p.Focus(field, onerender.FocusOptions{})
	p.SetSelectionRange(field, 0, 5, false)
	box, _ := p.BoundingClientRect(field)
	x, y := float32(box.X+8), float32(box.Y+box.H/2)
	j := w.injector()
	j.PointerMove(w.plat, x, y)
	j.PointerButton(w.plat, event.ButtonLeft, true)
	j.PointerMove(w.plat, x+40, y)
	app.settle()
	j.PointerMove(w.plat, -20, y)
	app.settle()
	data, allowed, ok := j.StartedDrag(w.plat)
	if !ok || allowed&event.DragMove == 0 || string(data["text/plain;charset=utf-8"]) != "drag " {
		t.Fatal(ok, allowed, data)
	}
	return app, w
}

func fieldID(t *testing.T, w *Window, sel string) onerender.NodeID {
	t.Helper()
	n, err := w.find(sel, 0)
	if err != nil {
		t.Fatal(err)
	}
	return w.doc.PageID(n.ID())
}

func value(t *testing.T, w *Window, sel string) string {
	t.Helper()
	s, _ := w.doc.Page().State(fieldID(t, w, sel))
	return s.Value
}

// drop brings a drag over a window and lets go at y.
func dropAt(t *testing.T, app *App, w *Window, y float32) {
	t.Helper()
	j := w.injector()
	if !j.DragEnter(w.plat, oneplatform.DragData{Text: "drag "}, event.DragCopy|event.DragMove|event.DragLink, 20, y) {
		t.Fatal("the window takes no drags")
	}
	j.DragOver(w.plat, 20, y)
	j.Drop(w.plat, 20, y)
	app.settle()
}

func finish(t *testing.T, app *App, w *Window, a event.DragAction) {
	t.Helper()
	if !w.injector().CompleteDrag(w.plat, a) {
		t.Fatal("no drag to end")
	}
	app.settle()
	if w.drag.handed || w.doc.Page().IsExternalDrag() {
		t.Fatal("the drag is still open")
	}
}

// A drag that moves editable text must delete it exactly when the text was
// taken as a move, on every way a drag can end.
func TestMovedTextIsDeletedOnlyWhenMoved(t *testing.T) {
	for name, a := range map[string]struct {
		did  event.DragAction
		want string
	}{
		"another program moved it":  {event.DragMove, "me away"},
		"another program copied it": {event.DragCopy, "drag me away"},
		"another program linked it": {event.DragLink, "drag me away"},
		"refused or cancelled":      {event.DragNone, "drag me away"},
	} {
		t.Run(name, func(t *testing.T) {
			app, w := startTextDrag(t)
			finish(t, app, w, a.did)
			if got := value(t, w, "#from"); got != a.want {
				t.Fatalf("%q, want %q", got, a.want)
			}
		})
	}
	t.Run("Escape", func(t *testing.T) {
		app, w := startTextDrag(t)
		w.injector().KeyPress(w.plat, keys.KeyEscape)
		app.settle()
		if _, _, ok := w.injector().StartedDrag(w.plat); ok || w.drag.handed || value(t, w, "#from") != "drag me away" {
			t.Fatal(ok, w.drag.handed, value(t, w, "#from"))
		}
	})
	t.Run("the same page", func(t *testing.T) {
		app, w := startTextDrag(t)
		dropAt(t, app, w, 45)
		finish(t, app, w, event.DragMove)
		if from, to := value(t, w, "#from"), value(t, w, "#to"); from != "me away" || to != "drag " {
			t.Fatalf("%q %q", from, to)
		}
	})
	// A system that answered the drop before the page had it still says move.
	t.Run("the same page refuses", func(t *testing.T) {
		app, w := startTextDrag(t)
		dropAt(t, app, w, 75)
		finish(t, app, w, event.DragMove)
		if got := value(t, w, "#from"); got != "drag me away" {
			t.Fatalf("%q", got)
		}
	})
	for name, c := range map[string]struct {
		y          float32
		effect     string // what its field answers, "" for the default, a copy
		from, into string
	}{
		"another window moves":   {45, "move", "me away", "drag "},
		"another window copies":  {45, "", "drag me away", "drag "},
		"another window refuses": {75, "", "drag me away", ""},
	} {
		t.Run(name, func(t *testing.T) {
			app, w := startTextDrag(t)
			other, err := app.NewWindow(WithHTML(moveHTML))
			if err != nil {
				t.Fatal(err)
			}
			p := other.doc.Page()
			for _, typ := range []string{"dragover", "drop"} {
				p.AddEventListener(onerender.NodeWindow, typ, func(e *onerender.Event) {
					if p.Tag(e.Target) == "input" && e.Type == "dragover" && c.effect != "" {
						e.PreventDefault()
						e.DataTransfer.SetDropEffect(c.effect)
					}
					if p.Tag(e.Target) == "div" {
						e.PreventDefault()
						if e.Type == "drop" {
							e.DataTransfer.SetDropEffect("none")
						}
					}
				}, onerender.ListenerOptions{})
			}
			app.settle()
			dropAt(t, app, other, c.y)
			finish(t, app, w, event.DragMove)
			if from, to := value(t, w, "#from"), value(t, other, "#to"); from != c.from || to != c.into {
				t.Fatalf("%q %q, want %q %q", from, to, c.from, c.into)
			}
		})
	}
}

// Selected page text leaves as text and HTML, shown as what is highlighted.
func TestDragSelectedPageText(t *testing.T) {
	app, err := New(WithHeadless(true), WithID("org.example.text"), WithSize(300, 200),
		WithHTML(`<body style="margin:0"><p style="margin:0;height:40px"><a href="https://example.org/">linked words</a> here</p></body>`))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	app.settle()
	w := app.Main()
	p := w.doc.Page()
	p.SelectAll()
	rects := p.SelectionRects()
	if len(rects) == 0 {
		t.Fatal("nothing selected")
	}
	x, y := float32(rects[0].X+4), float32(rects[0].Y+rects[0].H/2)
	j := w.injector()
	j.PointerMove(w.plat, x, y)
	j.PointerButton(w.plat, event.ButtonLeft, true)
	j.PointerMove(w.plat, x+40, y)
	app.settle()
	j.PointerMove(w.plat, -20, y)
	app.settle()
	data, _, ok := j.StartedDrag(w.plat)
	// The text of a link stays the text, not the link's address.
	if !ok || string(data["text/plain;charset=utf-8"]) != "linked words here" || len(data["text/html"]) == 0 {
		t.Fatalf("%v %q", ok, data)
	}
	if img, _ := w.dragPicture(); img == nil {
		t.Fatal("no picture")
	}
}
