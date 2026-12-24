package oneapp

import (
	"context"
	"testing"
	"time"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

func headless(t *testing.T, opts ...Option) (*App, func()) {
	t.Helper()
	app, err := New(append([]Option{WithHeadless(true), WithID("org.example.links"), WithSize(400, 300)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	step := func() {
		for range 3 {
			if _, err := app.Step(ctx, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	step()
	return app, step
}

// A followed link reaches the opener unless a listener cancelled the click, and
// Enter on a focused link follows it.
func TestLinksFollow(t *testing.T) {
	app, step := headless(t, WithHTML(`<body><a id="a" href="https://example.com/a">a</a> <a id="b" href="https://example.com/b">b</a></body>`))
	w := app.Main()
	b, _ := w.doc.Find("#b")
	w.doc.On(b, "click", func(e *changeset.Event) { e.PreventDefault() })
	for _, id := range []string{"#a", "#b"} {
		n, _ := w.doc.Find(id)
		w.doc.Page().Activate(w.doc.PageID(n))
		step()
	}
	a, _ := w.doc.Find("#a")
	w.doc.Page().Focus(w.doc.PageID(a), onerender.FocusOptions{})
	if err := w.pressChord("Enter", 1); err != nil {
		t.Fatal(err)
	}
	step()
	got := app.openedURLs()
	if len(got) != 2 || got[0] != "https://example.com/a" || got[1] != "https://example.com/a" {
		t.Fatalf("opened %q", got)
	}
}

// A panic in a listener is reported and the app runs on; one in posted work goes
// on unless a handler says otherwise.
func TestFaults(t *testing.T) {
	app, step := headless(t, WithHTML(`<body><button id="b">b</button></body>`), WithCrashReports(""))
	w := app.Main()
	var seen []FaultSource
	app.OnFault(func(f *Fault) { seen, f.Continue = append(seen, f.Source), true })
	b, _ := w.doc.Find("#b")
	w.doc.On(b, "click", func(*changeset.Event) { panic("listener") })
	w.doc.Page().Activate(w.doc.PageID(b))
	app.Post(func() { panic("posted") })
	step()
	if len(seen) != 2 || seen[0] != FaultEventHandler || seen[1] != FaultUI {
		t.Fatalf("faults %v", seen)
	}
}

func TestDeliverURL(t *testing.T) {
	app, step := headless(t)
	var got []string
	app.OnURLOpened(func(u string) { got = append(got, u) })
	for _, bad := range []string{"no scheme here", "notes:/a\x07", ""} {
		if app.DeliverURL(bad) {
			t.Errorf("DeliverURL(%q) = true", bad)
		}
	}
	if !app.DeliverURL("notes:/item/1") {
		t.Fatal("DeliverURL = false")
	}
	step()
	if len(got) != 1 {
		t.Fatalf("delivered %q", got)
	}
}

// After a jump to a fragment that cannot take focus, Tab continues from it.
func TestTabAfterFragment(t *testing.T) {
	app, step := headless(t, WithHTML(`<body><a id="f" href="#t">jump</a> <button id="before">b</button><h2 id="t">H</h2><button id="after">a</button></body>`))
	w := app.Main()
	f, _ := w.doc.Find("#f")
	fx, fy := 5.0, 5.0
	if r, ok := w.doc.BoundingClientRect(f); ok {
		fx, fy = r.X+r.W/2, r.Y+r.H/2
	}
	w.click(fx, fy)
	step()
	if err := w.pressChord("Tab", 1); err != nil {
		t.Fatal(err)
	}
	step()
	after, _ := w.doc.Find("#after")
	if got := w.doc.Page().Focused(); got != w.doc.PageID(after) {
		t.Fatalf("focused %q", describeFocus(w))
	}
}

// status asked before the loop has turned describes a drawn window.
func TestStatusBeforeFirstFrame(t *testing.T) {
	app, err := New(WithHeadless(true), WithID("org.example.status"), WithHTML(`<body>x</body>`))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { done <- app.newHandler().Call("status", nil).Text }()
	for {
		select {
		case text := <-done:
			if app.Main().frames == 0 {
				t.Fatalf("status answered before a frame was drawn: %s", text)
			}
			return
		default:
			// Posted calls run without the loop drawing first.
			app.runPosts()
		}
	}
}

// With wrapping off, focus leaves the page at both ends and stays out until the
// next Tab.
func TestTabLeavesThePage(t *testing.T) {
	app, step := headless(t, WithHTML(`<body><button id="a">A</button><button id="b">B</button></body>`), WithTabWrap(false))
	w := app.Main()
	step()
	a, _ := w.doc.Find("#a")
	b, _ := w.doc.Find("#b")
	for i, c := range []struct {
		keys string
		want onerender.NodeID
	}{
		{"Tab", w.doc.PageID(a)}, {"Tab", w.doc.PageID(b)}, {"Tab", 0}, {"Tab", w.doc.PageID(a)},
		{"Shift+Tab", 0}, {"Shift+Tab", w.doc.PageID(b)},
	} {
		if err := w.pressChord(c.keys, 1); err != nil {
			t.Fatal(err)
		}
		step()
		if got := w.doc.Page().Focused(); got != c.want {
			t.Fatalf("step %d %s: focused %q", i, c.keys, describeFocus(w))
		}
	}
}
