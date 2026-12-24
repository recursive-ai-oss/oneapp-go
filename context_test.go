package oneapp_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"recursiveai.org/go/oneapp"
)

// A goroutine that waits for the UI goroutine is released however the app ends.
func TestContextEndsWithTheApp(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	defer cancel()
	for name, c := range map[string]struct {
		opts []oneapp.Option
		end  func(*oneapp.App) // nil leaves Run to end by itself
		ctx  context.Context
		fail bool // Run returns an error
	}{
		"Quit":              {end: (*oneapp.App).Quit},
		"last window":       {end: func(a *oneapp.App) { a.Post(func() { a.Main().Close() }) }},
		"context of Run":    {end: func(*oneapp.App) { cancel() }, ctx: cancelled},
		"an error from Run": {opts: []oneapp.Option{oneapp.WithFontFile("no-such-font.ttf")}, fail: true},
	} {
		t.Run(name, func(t *testing.T) {
			app, err := oneapp.New(append([]oneapp.Option{oneapp.WithHeadless(true), oneapp.WithHTML("<p>x</p>")}, c.opts...)...)
			if err != nil {
				t.Fatal(err)
			}
			defer app.Close()
			if app.Context().Err() != nil {
				t.Fatal("ended before it ran")
			}
			released := make(chan bool)
			go func() {
				<-app.Context().Done()
				released <- app.Post(func() {})
			}()
			if c.end != nil {
				app.Post(func() { c.end(app) })
			}
			ctx := c.ctx
			if ctx == nil {
				var stop context.CancelFunc
				ctx, stop = context.WithTimeout(context.Background(), 10*time.Second)
				defer stop()
			}
			if err := app.Run(ctx); (err != nil) != c.fail {
				t.Fatalf("Run: %v", err)
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatal("the app did not end by itself")
			}
			select {
			case posted := <-released:
				if posted {
					t.Error("Post took a function after the context was done")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("still waiting")
			}
		})
	}
}

// Do does not wait for a function that will never run.
func TestDoIsReleasedByClose(t *testing.T) {
	app, err := oneapp.New(oneapp.WithHeadless(true))
	if err != nil {
		t.Fatal(err)
	}
	answer := make(chan error)
	go func() { answer <- app.Do(context.Background(), func() {}) }()
	time.Sleep(50 * time.Millisecond) // let Do queue its function; there is no loop to run it
	app.Close()
	select {
	case err := <-answer:
		if !errors.Is(err, oneapp.ErrClosed) {
			t.Errorf("Do: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
	}
}
