package oneapp

import (
	"context"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform/shell"
)

func trayApp(t *testing.T, opts ...Option) (*App, context.Context) {
	t.Helper()
	opts = append([]Option{WithHeadless(true), WithID("org.example.tray"), WithSize(200, 120), WithHTML(`<body><p>hi</p></body>`)}, opts...)
	app, err := New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return app, ctx
}

// A tray app starts with no window, opens one on request, and keeps running when the window is
// closed.
func TestStartHiddenShowAndKeepAlive(t *testing.T) {
	app, ctx := trayApp(t, WithStartHidden(true))
	if app.Main() != nil {
		t.Fatal("WithStartHidden opened a window")
	}
	if running, err := app.Step(ctx, 0); err != nil || !running {
		t.Fatalf("hidden app stopped: %v %v", running, err)
	}
	w, err := app.ShowMainWindow()
	if err != nil || w == nil || app.Main() != w {
		t.Fatalf("ShowMainWindow: %v %v", w, err)
	}
	again, err := app.ShowMainWindow()
	if err != nil || again != w {
		t.Fatalf("a second ShowMainWindow opened another window: %v %v", again, err)
	}
	w.Close()
	if running, err := app.Step(ctx, 0); err != nil || !running {
		t.Fatalf("app ended with its last window: %v %v", running, err)
	}
	w2, err := app.ShowMainWindow()
	if err != nil || w2 == nil || w2 == w {
		t.Fatalf("no new window after close: %v %v", w2, err)
	}
}

// Without keep-alive the app still ends with its last window.
func TestLastWindowEndsApp(t *testing.T) {
	app, ctx := trayApp(t)
	app.Main().Close()
	if running, _ := app.Step(ctx, 0); running {
		t.Fatal("app kept running with no window and no tray")
	}
	if _, err := app.ShowMainWindow(); err != ErrClosed {
		t.Fatalf("ShowMainWindow after the end: %v", err)
	}
}

// Tray events show the window, quit, or reach the program's own handler.
func TestTrayEventRouting(t *testing.T) {
	app, ctx := trayApp(t, WithStartHidden(true))
	var items []string
	onItem := func(id string) { items = append(items, id) }
	app.trayEvent(shell.TrayEvent{Kind: shell.TrayEventActivate}, onItem)
	if app.Main() == nil {
		t.Fatal("a click on the icon did not show the window")
	}
	app.Main().Close()
	app.trayEvent(shell.TrayEvent{Kind: shell.TrayEventMenuItem, ItemID: TrayItemShow}, onItem)
	if app.Main() == nil {
		t.Fatal("the Show item did not show the window")
	}
	app.trayEvent(shell.TrayEvent{Kind: shell.TrayEventMenuItem, ItemID: "mute"}, onItem)
	if len(items) != 1 || items[0] != "mute" {
		t.Fatalf("items %q", items)
	}
	app.trayEvent(shell.TrayEvent{Kind: shell.TrayEventMenuItem, ItemID: TrayItemQuit}, onItem)
	if running, _ := app.Step(ctx, 0); running {
		t.Fatal("the Quit item did not quit")
	}
}
