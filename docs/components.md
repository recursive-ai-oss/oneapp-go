# Components

The template language (bindings, `if`, `each`, slots, scoped CSS) is oneui's;
see its [guide](https://pkg.go.dev/recursiveai.org/go/oneui). This page is about
building an app from components.

## Logic in plain Go, handed to components

Keep what the app knows in ordinary types with no user interface, give them to
components as parameters (`oneui:"param"`) and let them say when they change.
No container is needed: the code that makes a component passes what it needs.

```go
package gallery

import (
    "slices"

    "recursiveai.org/go/oneui"
)

// Library is a service: plain Go with no user interface, shared by every
// component that is given it.
type Library struct {
    books    []string
    onChange []func()
}

// Books returns the titles.
func (l *Library) Books() []string { return slices.Clone(l.books) }

// Add stores a title and tells the listeners.
func (l *Library) Add(title string) {
    l.books = append(l.books, title)
    for _, fn := range l.onChange {
        if fn != nil {
            fn()
        }
    }
}

// OnChange registers fn and returns a function that removes it.
func (l *Library) OnChange(fn func()) (remove func()) {
    l.onChange = append(l.onChange, fn)
    i := len(l.onChange) - 1
    return func() { l.onChange[i] = nil }
}

// Shelf shows a Library.
type Shelf struct {
    oneui.Base
    // Library is the service, handed in by whoever makes the component.
    Library *Library `oneui:"param"`
    // Titles is what the page shows.
    Titles []string `oneui:"state"`

    stop func()
}

// OnMounted runs once the component is on the page.
func (s *Shelf) OnMounted() {
    s.SetTitles(s.Library.Books())
    s.stop = s.Library.OnChange(func() { s.SetTitles(s.Library.Books()) })
}

// OnDisposed runs when the component leaves the page.
func (s *Shelf) OnDisposed() { s.stop() }
```

```html
<ul>
  <template each="{Titles}" item="t" key="{t}">
    <li>{t}</li>
  </template>
</ul>
```

One `*Library` can be handed to several windows. It is used from the UI
goroutine only, so it needs no locks.

## The UI goroutine

Components, handlers and the methods of `App` and `Window` run on one
goroutine. Never make it wait. `App.Go` runs work elsewhere and brings the
result back:

```go
app.Go(func(ctx context.Context) (then func()) {
    text, err := os.ReadFile("report.txt") // off the UI goroutine
    return func() {                        // back on it
        if err != nil {
            show(err.Error())
            return
        }
        show(string(text))
    }
})
```

`App.Post` queues a function from any goroutine.

## What a component can ask for

A component that should also run in a browser uses package `host`, not package
`oneapp`: notifications, clipboard, opening addresses, share, location, print
and another window.

```go
func (p *MainPage) Save() {
    h := host.Of(p.Context())
    h.Notify(host.Notification{Title: "Saved"}, func(err error) {
        if err != nil {
            log.Print(err)
        }
    })
}
```

`oneapp.WindowOf(ctx)` gives a component its `*Window` when it is native only.

## Testing

See [Testing](testing.md): a component with its services is tested without a
window.

## Starting in steps

`oneapp.Run` does everything. An app that sets something up once the window
exists does it in steps:

```go
app, err := oneapp.New(
    oneapp.WithID("org.example.notes"),
    oneapp.WithTitle("Notes"),
    oneapp.WithRoot(newMainPage),
)
if err != nil {
    log.Fatal(err)
}
defer app.Close()
if err := app.Start(context.Background()); err != nil {
    log.Fatal(err)
}
// The main window exists now: set up what needs it here.
if err := app.Run(context.Background()); err != nil {
    log.Fatal(err)
}
```
