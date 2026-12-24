package oneapp

import (
	"context"
	"testing"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

type blank struct{ oneui.Base }

func (b *blank) Build(parent, before changeset.NodeID) {
	n := b.Context().CreateElement("div")
	b.Context().Insert(parent, n, before)
	b.Adopt(n)
}
func (b *blank) Update(uint64) {}

// A popup holds the keyboard: the "focused" window is the open popup even
// where the backend reports every window as focused.
func TestFocusedWindowIsOpenPopup(t *testing.T) {
	app, err := New(WithHeadless(true), WithID("org.example.p"), WithRoot(func() oneui.Component { return &blank{} }))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	go func() {
		time.Sleep(200 * time.Millisecond)
		app.Do(ctx, func() {
			main := app.Main()
			if w, _ := app.pickWindow("focused"); w != main {
				t.Errorf("without a popup the focused window is main, got %v", w)
			}
			p, err := app.NewWindow(WithSize(100, 80), WithPopup(main, PopupOptions{Anchor: changeset.Rect{W: 10, H: 10}, Grab: true}),
				WithRoot(func() oneui.Component { return &blank{} }))
			if err != nil {
				t.Error(err)
				return
			}
			if w, _ := app.pickWindow("focused"); w != p {
				t.Errorf("the open popup holds the keyboard, got %v", w)
			}
			p.Close()
			if w, _ := app.pickWindow("focused"); w != main {
				t.Errorf("after the popup closes, main again, got %v", w)
			}
		})
		app.Quit()
	}()
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
