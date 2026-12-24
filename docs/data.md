# Settings, data and networking

## Settings

```go
type Prefs struct {
    Accent string
    Dark   bool
}
```

```go
s, err := settings.OpenApp("org.example.notes", Prefs{Accent: "blue"})
if err != nil {
    log.Print(err) // the store holds the defaults and works
}
s.OnChange(func(p Prefs) { log.Print("accent ", p.Accent) })
err = s.Update(func(p *Prefs) { p.Accent = "violet" })
```

The file is replaced whole, so a crash never leaves half of it. It is at most
4 MiB; `settings.DataDir` names the folder for larger data. In a browser use
`settings.OpenStorage(browser.LocalStorage(id))`.

## Secrets

```go
app.SaveSecret("org.example.notes", "ada", []byte("token"), func(err error) {
    if err != nil {
        status(err.Error())
        return
    }
    app.Secret("org.example.notes", "ada", func(value []byte, err error) {
        if errors.Is(err, oneapp.ErrNoSecret) {
            status("sign in first")
        }
    })
})
```

Secrets go to the Secret Service (Linux), Credential Manager (Windows) or the
Keychain (macOS).

## Databases and files

There is no database in this library: use `database/sql` with the driver of
your choice, and keep its file under `settings.DataDir`. Files shipped with the
app are found with `oneapp.ResourcePath`.

## Undo

```go
h := w.UndoHistory() // Ctrl+Z and Ctrl+Shift+Z now run it
err := h.Apply(undo.Value("Rename", title, "Draft 2", func(v string) { title = v }, ""))
```

A text field keeps its own typing history; the window's history is for your
data. `History.Group` makes several edits one step.

## Networking

Your code uses `net/http` as usual, on a goroutine of `App.Go`. Pictures and
fonts that a page names come through [`WithFetcher`](fonts-and-images.md). A
component that also runs in a browser uses `browser.HostFetcher`, `GetJSON` and
`PostJSON`, so that the page decides how requests are signed in:

```go
type Item struct{ Name string }
go func() { // never block the page's thread
    items, err := browser.GetJSON[[]Item](ctx, "api/items")
    log.Print(len(items), err)
}()
```
