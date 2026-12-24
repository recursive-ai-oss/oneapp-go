# Device and power

## Location

```go
app.Locate(location.Options{DesktopID: "org.example.notes"}, time.Minute, func(p location.Position, err error) {
    if err != nil {
        status(err.Error())
        return
    }
    log.Print(p.Latitude, p.Longitude)
})
```

Linux asks GeoClue or the location portal and macOS Core Location (the bundle
needs `locationUsage` in `oneapp.json`). Windows has no location service here.
`App.WatchLocation` follows the position.

## Proof of presence

```go
if app.CanConfirmPresence() {
    app.ConfirmPresence("show the recovery key", func(err error) {
        if err == nil {
            status("it is you")
        }
    })
}
```

Only macOS has a prompt. Linux and Windows answer that it is unsupported: fall
back to your own password.

## Sleep, lock and power

```go
app.OnPower(func(e power.Event) {
    if e.Kind == power.Suspending {
        save()
    }
})
app.Go(func(ctx context.Context) func() {
    release, err := app.Power().Inhibit(ctx, power.Sleep, "Exporting")
    if err != nil {
        return nil
    }
    defer release()
    // ... the long work ...
    return nil
})
```

## Camera

Desktop systems have no camera application to ask, so `App.Capture` answers a
`*DeviceError` there. In a browser use `browser.CapturePhoto`.
