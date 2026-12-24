# Windows

Windows are decorated and resizable by default. `App.Main` is the first one.

```go
w, err := app.NewWindow(
    oneapp.WithTitle("Settings"),
    oneapp.WithSize(480, 360),
    oneapp.WithMinSize(320, 240),
    oneapp.WithRoot(settingsPage),
    oneapp.WithRememberPlacement("settings"),
    oneapp.WithCloseRequested(func(*oneapp.Window) bool {
        return !unsaved // false keeps the window open
    }),
)
```

The app ends when its last main window closes, unless it has a tray icon or
`WithKeepAlive`.

## Dialogs, overlays and popups

```go
dialog, err := app.NewWindow(oneapp.WithDialogParent(w), oneapp.WithRoot(settingsPage))

overlay, err := app.NewWindow(
    oneapp.WithOverlay(oneapp.OverlayOptions{
        Anchors:            oneapp.AnchorTop | oneapp.AnchorRight,
        Margin:             16,
        FallbackToToplevel: true,
    }),
    oneapp.WithSize(240, 80),
    oneapp.WithRoot(settingsPage),
)
```

An overlay stays above other windows at the edges you anchor it to. Where the
window system has no overlays, opening fails unless `FallbackToToplevel`.
`WithPopup` makes a window placed against a rectangle of its parent. Dialogs
inside a page are the HTML `dialog` element or the kit's `Dialog`.

## Place and state

```go
if w.CanPlace() { // Wayland does not let a program move its windows
    _ = w.Center()
}
if w.CanKeepAbove() {
    _ = w.SetKeepAbove(true)
}
for _, d := range app.Displays() {
    log.Printf("display %v at %g×", d.Bounds, d.Scale)
}
```

`Window.Maximize`, `Minimize`, `SetFullscreen` and `Restore` change the state,
`WithRememberPlacement` keeps it between runs, and `WithWindowEvents` reports
changes. An element goes fullscreen with `Window.RequestFullscreen`.

On Wayland a program cannot place its windows. Keeping a window above others
depends on the compositor: ask `CanKeepAbove`.

## Zoom and find

Ctrl (Command) with plus, minus and 0 zoom the page, and Ctrl+F opens a find
bar. `SetZoom`, `OpenFind` and `SetFindQuery` do it from code;
`WithZoomShortcuts(false)` and `WithFindShortcut(false)` switch the keys off.

## Drawing and memory

Pages are drawn on the GPU where there is one and on the CPU otherwise;
`Window.PresenterStatus` says which and why, and `WithPresenter` forces the CPU.
Only what changed is drawn, and an unchanged window draws nothing. It frees its
caches after `WithIdleTrim`.
