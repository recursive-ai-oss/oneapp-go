# System integration

## Documents, links and one copy

```go
err := oneapp.Run(
    oneapp.WithID("org.example.notes"),
    oneapp.WithSingleInstance(true),
    oneapp.WithDocumentTypes(oneapp.DocumentType{
        Extension: ".note", MediaType: "application/x-note", Description: "Note",
    }),
    oneapp.WithDocumentHandler(func(app *oneapp.App, d oneapp.Document) {
        log.Print("open ", d.Path)
    }),
    oneapp.WithURLSchemes("notes"),
    oneapp.WithRoot(newMainPage),
)
```

With `WithSingleInstance`, a second start hands its arguments to the running
app and exits. Also declare `documentTypes` and `urlSchemes` in `oneapp.json`,
so that installers register them; `App.RegisterDocumentTypes` and
`RegisterURLSchemes` do it at run time where `App.CanRegister`.

```go
app.OnURLOpened(func(address string) {
    log.Print("asked to open ", address) // untrusted text: check it
})
```

`App.AddRecentDocument` puts a file on the desktop's recent list.

## Lifecycle

```go
app.OnLifecycle(func(s oneapp.LifecycleState) {
    if s == oneapp.SessionEnding {
        save()
    }
})
```

## Login start, taskbar and dock

```go
if app.CanAutostart() {
    err := app.EnableAutostart("--hidden")
    if err != nil {
        status(err.Error())
    }
}
_ = app.Main().SetBadgeCount(3)
_ = app.Main().SetTaskbarProgress(oneapp.ProgressNormal, 0.4)
```

`App.OnReopen` hears a click on the Dock icon of a running macOS app.

## Share

```go
app.Share(share.Request{Text: "Read this", URL: "https://example.org"}, func(_ share.Status, err error) {
    if errors.Is(err, share.ErrUnavailable) {
        status("nothing here can share")
    }
})
```

Linux has no share service, so sharing fails there with `share.ErrUnavailable`.

## Permissions

`App.PermissionStatus` says what the system would answer for the camera,
microphone, notifications or location, and `App.RequestPermission` asks the
person; `PermissionUnavailable` means the
desktop has no such question.

## Without the machine

A headless app keeps login entries, registrations, secrets and notifications in
memory. `WithDesktopServices` chooses otherwise.
