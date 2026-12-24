package oneapp

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// Calls made from inside the loop neither wait nor deadlock, and background
// work learns that the app ended.
func TestCallsFromTheLoop(t *testing.T) {
	app, _, step := stepped(t, WithHTML("<p>"))
	var got []string
	var failed []error
	ended := make(chan struct{})
	app.Post(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		failed = append(failed, app.Do(ctx, func() { got = append(got, "do") }))
		app.SaveSecret("s", "a", []byte("v"), func(err error) { failed = append(failed, err) })
		app.Secret("s", "a", func(v []byte, err error) { got, failed = append(got, string(v)), append(failed, err) })
		if _, err := app.Step(ctx, 0); err == nil {
			t.Error("Step inside the loop ran")
		}
		app.Go(func(ctx context.Context) func() {
			<-ctx.Done()
			close(ended)
			return nil
		})
		if err := app.Close(); err != nil {
			t.Error(err)
		}
		got = append(got, "after close")
	})
	step()
	if app.Closed() {
		// Close inside the loop only asked to quit; this one releases.
		app.Close()
	}
	if !slices.Equal(got, []string{"do", "v", "after close"}) || errors.Join(failed...) != nil {
		t.Errorf("got %v, %v", got, errors.Join(failed...))
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("the context of Go outlived the app")
	}
}

func TestSerialKeepsOrder(t *testing.T) {
	var s serial
	var got []int
	release := make(chan struct{})
	first := inOrder(&s, func(context.Context) (int, error) { <-release; got = append(got, 1); return 0, nil })
	second := inOrder(&s, func(context.Context) (int, error) { got = append(got, 2); return 0, nil })
	done := make(chan struct{})
	go func() { second(context.Background()); close(done) }()
	go first(context.Background())
	close(release)
	<-done
	if !slices.Equal(got, []int{1, 2}) {
		t.Error(got)
	}
}
