# Menus, tray, notifications and dialogs

Calls that wait for the system or the person take a function, which runs on the
UI goroutine.

## Menu bar

```go
err := app.Main().SetMenuBar([]menu.Menu{{
    Title: "&File",
    Items: []menu.Item{
        {ID: "new", Label: "&New", Shortcut: "Ctrl+N"},
        {Kind: menu.Separator},
        {ID: "quit", Label: "&Quit", Shortcut: "Ctrl+Q"},
    },
}}, func(id string) {
    if id == "quit" {
        app.Quit()
    }
})
```

Windows and macOS show it natively and run its shortcuts. Linux shows it only
where the desktop has a global menu, without running shortcuts: ask
`Window.MenuBarShown` and draw a bar in the page (the kit's `Menubar`) while it
is false. `Window.ShowMenu` opens a popup menu.

## Tray

```go
app.ShowTray(shell.TrayOptions{
    IconName: "document-new",
    Menu: []menu.Item{
        {ID: oneapp.TrayItemShow, Label: "Show"},
        {ID: oneapp.TrayItemQuit, Label: "Quit"},
    },
}, nil, func(_ *shell.Tray, err error) {
    if err != nil {
        status("this desktop has no tray")
    }
})
```

While the icon exists the app runs without windows; `WithStartHidden` starts
that way. Some Linux desktops have no tray.

## Notifications

```go
app.Notify(oneapp.Notification{
    Title:   "Export finished",
    Body:    "report.pdf",
    Buttons: []oneapp.NotificationAction{{Label: "Open", OnClick: func() { app.OpenPath("report.pdf", nil) }}},
}, func(err error) {
    if err != nil {
        status(err.Error())
    }
})
```

From a component use `host.Of(ctx).Notify`. On macOS the app must run from a
bundle. Not every desktop shows buttons.

## File dialogs

```go
app.Main().ChooseFiles(oneapp.FileChoice{
    Title:    "Attach",
    Multiple: true,
    Filters:  []shell.FileFilter{{Name: "Pictures", Globs: []string{"*.png", "*.jpg"}}},
}, func(paths []string) { // empty when dismissed
    for _, p := range paths {
        status(p)
    }
})
```

Set `Save` for a save dialog and `Folder` to choose folders. `App.OpenPath`,
`RevealPath` and `OpenURL` hand files and addresses to other programs.

## Global hotkeys, screenshots, clipboard

`App.Desktop` gives the
[shell](https://pkg.go.dev/recursiveai.org/go/oneplatform/shell) services for
global shortcuts and tray updates; `App.Platform` gives the clipboard and the
rest of [oneplatform](https://pkg.go.dev/recursiveai.org/go/oneplatform). On
Linux these go through the desktop portals, so the desktop may ask the person.
