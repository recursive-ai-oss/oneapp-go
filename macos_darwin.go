//go:build darwin && !ios && (amd64 || arm64)

package oneapp

import (
	"context"
	"net/url"

	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneplatform/shell"
)

// startMacDesktop opens the desktop services before the loop runs and hands on
// what the system asks the application to open. AppKit belongs to the main
// thread, so opening them later from another goroutine would wait for the
// loop. Call it on the main thread. A headless app has nothing to open.
func (a *App) startMacDesktop(ctx context.Context) {
	if a.cfg.Headless {
		return
	}
	d, err := a.desktopShell(ctx)
	if err != nil {
		return // no window server: each use reports it
	}
	events, err := d.OpenEvents()
	if err != nil {
		return
	}
	go func() {
		for act := range events {
			args := make([]string, len(act.Args))
			for i, s := range act.Args {
				args[i] = openArgument(s)
			}
			act.Args = args
			if !a.Post(func() { a.activated(act) }) {
				return
			}
		}
	}()
}

// openArgument is what a launch would have passed for an address the system
// asks to open: the path of a file, else the address.
func openArgument(address string) string {
	if u, err := url.Parse(address); err == nil && u.Scheme == "file" && u.Path != "" {
		return u.Path
	}
	return address
}

// macMenuBar returns the menus on the system's menu bar, each as an item whose
// children are its entries; none before the desktop services are open.
func macMenuBar(d *shell.Desktop) []menu.Item {
	if d == nil {
		return nil
	}
	var out []menu.Item
	for _, m := range d.MenuBar() {
		out = append(out, menu.Item{Label: m.Title, Children: m.Items})
	}
	return out
}

func macChooseMenuItem(d *shell.Desktop, path []string) bool {
	return d != nil && d.ChooseMenuBarItem(path...)
}

// macPanel reports whether a file panel is open and, asked to end it, presses
// its accept or cancel button.
func macPanel(d *shell.Desktop, action string) (open, ended bool) {
	if d == nil {
		return false, false
	}
	switch action {
	case "accept", "cancel":
		return false, d.EndPanel(action == "accept")
	}
	return d.PanelOpen(), false
}
