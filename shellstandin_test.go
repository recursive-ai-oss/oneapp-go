package oneapp

import (
	"context"
	"testing"

	"recursiveai.org/go/oneplatform/shell"
)

// A headless app's desktop services need no session bus.
func TestHeadlessDesktopIsStandIn(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent")
	a, _, _ := stepped(t, WithHTML(`<p>x</p>`))
	d, err := a.desktopShell(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Notify(context.Background(), shell.Notification{ID: "n", Title: "Title"}); err != nil {
		t.Fatal(err)
	}
	if got := a.standShell.Notifications(); len(got) != 1 || got[0].Title != "Title" {
		t.Fatalf("notifications: %+v", got)
	}
}
