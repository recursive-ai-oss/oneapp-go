package oneapp

import (
	"context"
	"testing"
	"time"
)

// An animation runs to its end with no input: the loop moves the page's clock
// at the wake-ups it asked for.
func TestAnimationRunsUnprompted(t *testing.T) {
	// The animation is timed from the page's creation, so it is long enough
	// that a slow machine cannot finish it before the check below.
	a, err := New(WithHeadless(true), WithHTML(`<style>@keyframes f{from{opacity:0}to{opacity:1}} #a{animation:f 3s}</style><div id="a">x</div>`))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Step(ctx, 0); err != nil {
		t.Fatal(err)
	}
	// What any input event does before it is delivered.
	a.Main().doc.Page().SetTime(a.nowMS())
	if !a.Main().doc.Page().Animating() {
		t.Fatal("the animation did not start")
	}
	for end := time.Now().Add(20 * time.Second); a.Main().doc.Page().Animating(); {
		if time.Now().After(end) {
			t.Fatalf("still animating; the page clock is at %v ms", a.Main().doc.Page().Time())
		}
		if _, err := a.Step(ctx, 20*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
}
