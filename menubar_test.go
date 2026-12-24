package oneapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/dbus"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/menu"
)

func testMenus(open string) []menu.Menu {
	return []menu.Menu{{Title: "&File", Items: []menu.Item{
		{ID: "open", Label: open}, {ID: "off", Label: "Off", Disabled: true},
		{Label: "More", Children: []menu.Item{{ID: "deep", Label: "&Deep"}}}}}}
}

func TestMenuBarHeadless(t *testing.T) {
	if nativeShell() {
		t.Skip("the system always shows the menu bar here")
	}
	a, err := New(WithHeadless(true), WithHTML("<p>menu</p>"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	w := a.Main()
	var chosen []string
	var changes []bool
	w.OnMenuBarShownChanged(func(shown bool) { changes = append(changes, shown) })
	if err := w.SetMenuBar(testMenus("&Open"), func(id string) { chosen = append(chosen, id) }); err != nil {
		t.Fatal(err)
	}
	if shown, why := w.MenuBarShown(); shown || !errors.Is(why, oneplatform.ErrNoMenuHost) {
		t.Errorf("without a global menu: %v %v", shown, why)
	}
	for _, up := range []bool{true, false} {
		a.menuHost = up
		a.reattachMenuBars()
		if shown, why := w.MenuBarShown(); shown != up || (why == nil) != up {
			t.Errorf("global menu up=%v: %v %v", up, shown, why)
		}
	}
	if !slices.Equal(changes, []bool{true, false}) {
		t.Errorf("changes %v", changes)
	}
	if !w.chooseMenuItem([]string{"File", "Open"}) || !w.chooseMenuItem([]string{"File", "More", "Deep"}) {
		t.Error("an enabled item was not chosen")
	}
	for _, path := range [][]string{{"File"}, {"File", "Off"}, {"File", "More"}, {"Nope", "Open"}} {
		if w.chooseMenuItem(path) {
			t.Errorf("chose %v", path)
		}
	}
	if _, err := a.Step(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"open", "deep"}) {
		t.Errorf("chosen %v", chosen)
	}
}

// TestMenuBarGlobalMenu plays the desktop's global menu on a session bus of
// its own, in a display session of its own.
func TestMenuBarGlobalMenu(t *testing.T) {
	if os.Getenv("ONEAPP_LIVE_SESSION") != "1" {
		t.Skip("opens a window and takes a name on the session bus; set ONEAPP_LIVE_SESSION=1 in a throwaway session")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	host, err := dbus.DialSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	a, err := New(WithID("org.oneapp.menutest"), WithHTML("<p>menu</p>"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	w := a.Main()
	var chosen string
	if err := w.SetMenuBar(testMenus("Open"), func(id string) { chosen = id }); err != nil {
		t.Fatal(err)
	}
	if shown, why := w.MenuBarShown(); shown || !errors.Is(why, oneplatform.ErrNoMenuHost) {
		t.Fatalf("before the host: %v %v", shown, why)
	}
	pump := func(what string, done func() bool) {
		t.Helper()
		for !done() {
			if ctx.Err() != nil {
				t.Fatal("timed out waiting for " + what)
			}
			if _, err := a.Step(ctx, 20*time.Millisecond); err != nil {
				t.Fatal(err)
			}
		}
	}
	shown := func() bool { ok, _ := w.MenuBarShown(); return ok }
	if _, err := host.RequestName(ctx, "com.canonical.AppMenu.Registrar", 0); err != nil {
		t.Fatal(err)
	}
	pump("the menu bar", shown)
	service, path := w.plat.AppMenu()
	menu := host.Object(service, dbus.ObjectPath(path))
	// call runs off the UI goroutine while the loop turns.
	call := func(method string, args ...any) *dbus.Message {
		t.Helper()
		var m *dbus.Message
		var err error
		done := make(chan struct{})
		go func() {
			defer close(done)
			m, err = menu.Call(ctx, "com.canonical.dbusmenu."+method, args...)
		}()
		pump(method, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	layout := func() string {
		var rev uint32
		var root struct {
			ID       int32
			Props    map[string]dbus.Variant
			Children []dbus.Variant
		}
		if err := call("GetLayout", int32(0), int32(-1), []string{}).Store(&rev, &root); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(root)
	}
	if got := layout(); !strings.Contains(got, "Open") || !strings.Contains(got, "File") {
		t.Errorf("layout %s", got)
	}
	if err := w.SetMenuBar(testMenus("Reopen"), func(id string) { chosen = "new " + id }); err != nil {
		t.Fatal(err)
	}
	if got := layout(); !strings.Contains(got, "Reopen") {
		t.Errorf("changed label did not arrive: %s", got)
	}
	var items []struct {
		ID    int32
		Props map[string]dbus.Variant
	}
	if err := call("GetGroupProperties", []int32{}, []string{"label"}).Store(&items); err != nil {
		t.Fatal(err)
	}
	id := int32(-1)
	for _, it := range items {
		if it.Props["label"].Value == "Reopen" {
			id = it.ID
		}
	}
	if id < 0 {
		t.Fatalf("no item labelled Reopen in %v", items)
	}
	call("Event", id, "clicked", dbus.Variant{Sig: "i", Value: int32(0)}, uint32(0))
	pump("the chosen item", func() bool { return chosen != "" })
	if chosen != "new open" {
		t.Errorf("chosen %q", chosen)
	}
	if _, err := host.ReleaseName(ctx, "com.canonical.AppMenu.Registrar"); err != nil {
		t.Fatal(err)
	}
	pump("the menu bar to go", func() bool { return !shown() })
}

// A choice from the menu bar while a dialog of the system's is up waits for the
// dialog: it is neither run behind it nor lost.
func TestMenuChoiceDuringDialog(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("AppKit's dialogs run their own loop")
	}
	a, err := New(WithHeadless(true), WithHTML("<p>menu</p>"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx := context.Background()
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	w := a.Main()
	var chosen []string
	if err := w.SetMenuBar(testMenus("Open"), func(id string) { chosen = append(chosen, id) }); err != nil {
		t.Fatal(err)
	}
	a.plat.Injector().Event(event.MenuChosen{Target: event.Target{Window: w.plat.ID()}, ID: "open"})
	a.whileModal(ctx, func() { time.Sleep(200 * time.Millisecond) })
	if len(chosen) != 0 {
		t.Fatalf("ran behind the dialog: %v", chosen)
	}
	if _, err := a.Step(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(chosen, []string{"open"}) {
		t.Fatalf("chosen %v after the dialog", chosen)
	}
}
