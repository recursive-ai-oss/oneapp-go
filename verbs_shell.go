package oneapp

import (
	"runtime"
	"strings"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/menu"
	"recursiveai.org/go/oneplatform/shell"
)

// The menu_bar verb reads and chooses from the window's menu bar and the tray
// menu. press_hotkey acts on the system's own hotkeys, so it answers only where
// the harness can reach them: on Windows and macOS, and in a headless app.

func (a *App) currentDesktop() *shell.Desktop {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	return a.desktop
}

func (a *App) menuBarVerb(c *call) (any, error) {
	state, err := c.str("global_menu", "")
	if err != nil {
		return nil, err
	}
	if state != "" {
		if !a.cfg.Headless || state != "up" && state != "down" {
			return nil, vErr(codeInvalid, "global_menu is up or down, in a headless app")
		}
		a.menuHost = state == "up"
		a.reattachMenuBars()
	}
	path, err := c.str("path", "")
	if err != nil {
		return nil, err
	}
	var tray *shell.Tray
	d := a.currentDesktop()
	if d != nil {
		if all := d.Trays(); len(all) > 0 {
			tray = all[len(all)-1]
		}
	}
	main := a.Main()
	// Windows and macOS hold the menu bar themselves; elsewhere, and in a
	// headless app, the app's own model is what there is.
	var plat *oneplatform.Window
	if main != nil && main.plat != nil && !a.cfg.Headless && nativeShell() {
		plat = main.plat
	}
	if path != "" {
		parts := strings.Split(path, " > ")
		ok := false
		switch {
		case parts[0] == "tray":
			ok = tray != nil && len(parts) > 1 && tray.Choose(parts[1:]...)
		case plat == nil:
			ok = main != nil && main.chooseMenuItem(parts)
		case runtime.GOOS == "darwin":
			ok = macChooseMenuItem(d, parts)
		default:
			ok = a.plat.Injector().ChooseMenuBarItem(plat, parts...)
		}
		if !ok {
			return nil, vErr(codeNoMatch, "no menu item %q that can be chosen", path)
		}
		return map[string]any{}, nil
	}
	menus := []map[string]any{}
	switch {
	case plat == nil:
		if main != nil {
			for _, m := range main.menu.menus {
				menus = append(menus, map[string]any{"title": menuText(m.Title), "enabled": true, "items": barItemsJSON(m.Items)})
			}
		}
	case runtime.GOOS == "darwin":
		// The one menu bar, with the application menu first.
		for _, m := range macMenuBar(d) {
			menus = append(menus, map[string]any{"title": m.Label, "enabled": true, "items": trayItemsJSON(m.Children)})
		}
	default:
		for _, m := range plat.MenuBar() {
			menus = append(menus, map[string]any{"title": menuText(m.Title), "enabled": true, "items": barItemsJSON(m.Items)})
		}
	}
	out := map[string]any{"menus": menus}
	if plat == nil && main != nil {
		out["shown"], _ = main.MenuBarShown()
	}
	if tray != nil {
		// frame is null while the system does not say where the icon is.
		t := map[string]any{"visible": !tray.Closed(), "frame": nil, "items": []map[string]any{}}
		if !tray.Closed() {
			t["items"] = trayItemsJSON(tray.Menu())
			if r, ok := tray.Bounds(); ok {
				t["frame"] = map[string]any{"x": r.X, "y": r.Y, "width": r.Width, "height": r.Height}
			}
		}
		out["tray"] = t
	}
	return out, nil
}

// nativeShell reports whether the system has a menu bar and hotkeys of its own
// that the harness can reach.
func nativeShell() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

// menuText is a menu bar label as the menu shows it, without the mnemonic
// marker.
func menuText(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "&&", "\x00"), "&", ""), "\x00", "&")
}

// menuEntry is one menu item as menu_bar lists it: the check state only for
// an item that has one, the shortcut only when it has one.
func menuEntry(title, key string, enabled, checkable, checked bool) map[string]any {
	e := map[string]any{"title": title, "enabled": enabled}
	if checkable {
		e["checked"] = checked
	}
	if key != "" {
		e["key"] = key
	}
	return e
}

func barItemsJSON(items []menu.Item) []map[string]any {
	out := []map[string]any{}
	for _, it := range items {
		if it.Kind == menu.Separator {
			out = append(out, map[string]any{})
			continue
		}
		e := menuEntry(menuText(it.Label), it.Shortcut, !it.Disabled, it.Kind == menu.Check || it.Kind == menu.Radio, it.Checked)
		if len(it.Children) > 0 {
			e["items"] = barItemsJSON(it.Children)
		}
		out = append(out, e)
	}
	return out
}

func trayItemsJSON(items []menu.Item) []map[string]any {
	out := []map[string]any{}
	for _, it := range items {
		if it.Hidden {
			continue
		}
		if it.Kind == menu.Separator {
			out = append(out, map[string]any{})
			continue
		}
		e := menuEntry(menuText(it.Label), it.Shortcut, !it.Disabled, it.Kind == menu.Check || it.Kind == menu.Radio, it.Checked)
		if len(it.Children) > 0 {
			e["items"] = trayItemsJSON(it.Children)
		}
		out = append(out, e)
	}
	return out
}

func (a *App) pressHotkeyVerb(c *call) (any, error) {
	if !nativeShell() && !a.cfg.Headless {
		return nil, vErr(codeUnavailable, "press_hotkey is for macOS and Windows; on Linux use the portal's own shortcut")
	}
	id, err := c.str("id", "")
	if err != nil {
		return nil, err
	}
	if d := a.currentDesktop(); d == nil || !d.PressShortcut(id) {
		return nil, vErr(codeNoMatch, "no hotkey %q is bound", id)
	}
	return map[string]any{}, nil
}
