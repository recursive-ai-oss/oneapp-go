package oneapp

import (
	"slices"
	"testing"

	"recursiveai.org/go/oneplatform/event"
)

// The system's word that the session ends reaches the app as that.
func TestSessionEndingReachesTheApp(t *testing.T) {
	app, _ := headlessPage(t, "<p>x")
	var heard []LifecycleState
	app.OnLifecycle(func(s LifecycleState) { heard = append(heard, s) })
	app.route(event.Lifecycle{State: event.SessionEnding})
	if !slices.Equal(heard, []LifecycleState{SessionEnding}) || !app.IsForeground() {
		t.Errorf("heard %v, foreground %t", heard, app.IsForeground())
	}
}
