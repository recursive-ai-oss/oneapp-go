package oneapp

import (
	"context"
	"runtime"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

func stepped(t *testing.T, opts ...Option) (*App, *Window, func()) {
	t.Helper()
	app, err := New(append([]Option{WithHeadless(true), WithID("org.example.display"), WithSize(800, 600)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	step := func() { app.settle() }
	step()
	return app, app.Main(), step
}

func TestZoomShortcutReflows(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body style="margin:0"><div style="height:3000px"></div>`))
	j := w.app.plat.Injector()
	// The zoom shortcuts use Command on macOS.
	mod := keys.KeyLeftControl
	if runtime.GOOS == "darwin" {
		mod = keys.KeyLeftMeta
	}
	for range 2 {
		j.Key(w.plat, mod, true)
		j.Key(w.plat, keys.KeyEqual, true)
		j.Key(w.plat, keys.KeyEqual, false)
		j.Key(w.plat, mod, false)
		step()
	}
	if vw, vh := w.doc.Page().Viewport(); w.Zoom() != 1.25 || vw != 640 || vh != 480 {
		t.Fatalf("zoom %v viewport %v x %v, want 1.25 and 640 x 480", w.Zoom(), vw, vh)
	}
	j.Key(w.plat, mod, true)
	j.Wheel(w.plat, 0, 1)
	j.Key(w.plat, mod, false)
	step()
	if w.Zoom() != 1.5 {
		t.Fatalf("zoom after the wheel %v, want 1.5", w.Zoom())
	}
	if err := w.SetZoom(9); err == nil {
		t.Fatal("a zoom of 9 was accepted")
	}
}

func TestCancelledZoomKeyKeepsZoom(t *testing.T) {
	_, w, step := stepped(t, WithHTML(`<body>`), WithSetup(func(p Page) {
		p.On(changeset.Root, "keydown", func(e *oneui.Event) { e.PreventDefault() })
	}))
	w.handle(event.Key{Key: keys.KeyEqual, Down: true, Modifiers: keys.Control})
	step()
	if w.Zoom() != 1 {
		t.Fatalf("zoom %v, want 1", w.Zoom())
	}
}

func TestVirtualListBuildsOnlyRowsInView(t *testing.T) {
	names := make([]int, 3000)
	for i := range names {
		names[i] = i
	}
	model := &kit.VirtualListModel{
		Len:  func() int { return len(names) },
		Key:  func(i int) string { return string(rune(names[i] + 0x4e00)) },
		Text: func(int) string { return "row" },

		Selection: kit.SelectOne,
	}
	_, w, step := stepped(t, WithRoot(func() oneui.Component { return &kit.VirtualList{Model: model, ID: "l"} }))
	count := func(sel string) int {
		n, err := w.selectAll(sel)
		if err != nil {
			t.Fatal(err)
		}
		return len(n)
	}
	if n := count(`[role="option"]`); n < 12 || n > 30 {
		t.Fatalf("%d rows built, want only those near the view", n)
	}
	model.ScrollToIndex(2999)
	step()
	last, err := w.find(`[aria-posinset="3000"]`, 0)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := w.doc.BoundingClientRect(last.ID())
	names = append([]int{3000, 3001}, names...)
	model.Inserted(0, 2)
	step()
	last, err = w.find(`[aria-posinset="3002"]`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := w.doc.BoundingClientRect(last.ID()); after.Y != before.Y {
		t.Fatalf("rows inserted above moved the view: %v then %v", before.Y, after.Y)
	}
}
