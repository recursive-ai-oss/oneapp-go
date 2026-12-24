package kit

import (
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneui/oneuitest"
)

func TestToasterExpiryRunsOnTheHostClock(t *testing.T) {
	m := &ToastModel{}
	page := oneuitest.Mount(t, &Toaster{Model: m})
	m.Show(Toast{Title: "Saved draft", Duration: 2 * time.Second})
	m.Show(Toast{Title: "Event created", Duration: 30 * time.Second})
	if n := strings.Count(page.HTML(), `role="status"`); n != 2 {
		t.Fatalf("%d toasts, want 2", n)
	}
	page.Advance(2100 * time.Millisecond)
	html := page.HTML()
	if strings.Contains(html, "Saved draft") || !strings.Contains(html, "Event created") {
		t.Fatalf("the 2 s toast goes and the 30 s toast stays:\n%s", html)
	}
	page.Advance(30 * time.Second)
	if strings.Contains(page.HTML(), "Event created") {
		t.Fatal("the 30 s toast leaves after 30 s")
	}
}

func TestToasterShowsTheNewestThree(t *testing.T) {
	m := &ToastModel{}
	page := oneuitest.Mount(t, &Toaster{Model: m})
	for _, s := range []string{"one", "two", "three", "four"} {
		m.Show(Toast{Title: s, Duration: -1})
	}
	html := page.HTML()
	if strings.Contains(html, ">one<") || !strings.Contains(html, ">four<") || strings.Count(html, `role="status"`) != 3 {
		t.Fatalf("only the newest %d show:\n%s", MaxVisibleToasts, html)
	}
}

func TestToastAction(t *testing.T) {
	m := &ToastModel{}
	page := oneuitest.Mount(t, &Toaster{Model: m})
	undone := false
	m.Show(Toast{Title: "Event created", ActionLabel: "Undo", OnAction: func() { undone = true }})
	page.Click("[role=status] button")
	if !undone || strings.Contains(page.HTML(), "Event created") {
		t.Fatalf("Undo runs the action (%v) and dismisses the toast", undone)
	}
}

func TestTooltipDelay(t *testing.T) {
	tt := &Tooltip{Text: "Add to library"}
	page := oneuitest.Mount(t, tt)
	if strings.Contains(page.HTML(), `role="tooltip"`) {
		t.Fatal("closed at first")
	}
	tt.enter()
	page.Advance(50 * time.Millisecond)
	if strings.Contains(page.HTML(), `role="tooltip"`) {
		t.Fatal("not shown before the 100 ms delay")
	}
	page.Advance(60 * time.Millisecond)
	if !strings.Contains(page.HTML(), "Add to library") {
		t.Fatal("shown after the delay")
	}
	tt.leave()
	if strings.Contains(page.HTML(), `role="tooltip"`) {
		t.Fatal("hidden when the pointer leaves")
	}
}
