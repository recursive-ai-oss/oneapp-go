# Navigation and links

## Screens

Package `router` is a back stack of in-app addresses. It has no user interface:
show the screen the current entry names.

```go
r, err := router.New(
    router.Route{Name: "home", Pattern: "/"},
    router.Route{Name: "note", Pattern: "/note/{id}"},
)
if err != nil {
    log.Fatal(err)
}
r.OnNavigate(func(c router.Change) {
    log.Print(c.Entry.Name, c.Entry.Params["id"])
})
if _, err := r.Push("/note/42"); err != nil {
    log.Print(err)
}
r.Back()
```

Give a window the router to connect Alt+Left, Alt+Right, the mouse's side
buttons and links that open the app:

```go
err = oneapp.Run(oneapp.WithRouter(r), oneapp.WithRoot(newMainPage))
```

`Window.SystemBack` does what a back gesture does: it closes an open dialog or
menu first. Parameters come from links anyone can send: check them.

In a browser, `browser.AttachRouter` keeps the address bar and the Back button
in step:

```go
detach, err := browser.AttachRouter(r, "/") // address bar and Back button
if err != nil {
    return
}
defer detach()
```

## Followed links

Web, mail and telephone links open in the system's program; `#fragment` links
scroll the page. Anything else does nothing until you handle it:

```go
app.OnLinkActivated(func(l *oneapp.LinkActivation) {
    if l.Kind == oneapp.LinkOther {
        l.Handled = true
        log.Print("route ", l.Href)
    }
})
```

`WithOpenLinks(false)` keeps links in the app, `WithURLOpener` replaces the
system's opener, and `WithVisitedLinks` makes `:visited` match.
