# Getting started

You need Go 1.24 or later. No C compiler.

## A project in three commands

```sh
go run recursiveai.org/go/oneapp/cmd/oneapp@latest new notes
cd notes
go run .
```

A window opens with a card, a text field and a button. The project is a normal
Go module: `main.go`, one component (`MainPage.go`, `MainPage.html`,
`MainPage.css`) and `oneapp.json`, which names the app. Now turn it into a
notes list. The finished program is in [tutorial](tutorial).

## The component

A component is a struct that embeds `oneui.Base`. Fields tagged
`oneui:"state"` get a `SetX` method, and only what is bound to them is updated.

```go
package main

import (
    "log"
    "slices"
    "strings"

    "recursiveai.org/go/oneapp/settings"
    "recursiveai.org/go/oneui"
)

// Note is one line of the list.
type Note struct {
    ID   int
    Text string
}

// Saved is what the app keeps between runs.
type Saved struct{ Notes []Note }

// MainPage is the window's component: a field, a button and the list.
type MainPage struct {
    oneui.Base
    // Draft is what is typed in the field.
    Draft string `oneui:"state"`
    // Notes are the lines shown.
    Notes []Note `oneui:"state"`

    store *settings.Store[Saved]
}

// NewMainPage returns the page with the notes the store holds.
func NewMainPage(store *settings.Store[Saved]) *MainPage {
    return &MainPage{store: store, Notes: slices.Clone(store.Value().Notes)}
}

// Add appends a note, unless it is blank, and empties the field.
func (p *MainPage) Add(text string) {
    text = strings.TrimSpace(text)
    if text == "" {
        return
    }
    id := 1
    if n := len(p.Notes); n > 0 {
        id = p.Notes[n-1].ID + 1
    }
    p.SetNotes(append(p.Notes, Note{ID: id, Text: text}))
    p.SetDraft("")
    p.save()
}

// Remove deletes the note with the id.
func (p *MainPage) Remove(id int) {
    p.SetNotes(slices.DeleteFunc(p.Notes, func(n Note) bool { return n.ID == id }))
    p.save()
}

func (p *MainPage) save() {
    err := p.store.Set(Saved{Notes: slices.Clone(p.Notes)})
    if err != nil {
        log.Print(err)
    }
}
```

The template beside it has the same name. `{...}` is Go. `Button`, `Input` and
`Theme` come from the [kit](kit.md).

```html
<Theme>
  <div class="page">
    <h1>Notes</h1>
    <div class="row">
      <Input ID="draft" Label="New note" Placeholder="Write a note" Value="{Draft}"
             OnChange="{func(s string) { SetDraft(s) }}" OnSubmit="{func(s string) { Add(s) }}" />
      <Button ID="add" OnClick="{func() { Add(Draft) }}">Add</Button>
    </div>
    <ul>
      <template each="{Notes}" item="n" key="{n.ID}">
        <li>
          <span class="note">{n.Text}</span>
          <Button Variant="ghost" Size="sm" OnClick="{func() { Remove(n.ID) }}">Delete</Button>
        </li>
      </template>
    </ul>
  </div>
</Theme>
```

The stylesheet is scoped to this component:

```css
.page { padding: 24px; display: flex; flex-direction: column; gap: 12px; }
h1 { margin: 0; font-size: 20px; }
.row { display: flex; gap: 8px; }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
```

## The program

```go
// Command tutorial is the program the getting started page builds.
package main

import (
    _ "embed"
    "log"

    "recursiveai.org/go/oneapp"
    "recursiveai.org/go/oneapp/settings"
    "recursiveai.org/go/oneui"
)

//go:embed oneapp.json
var project []byte

//go:generate go run recursiveai.org/go/oneapp/cmd/oneapp generate -use recursiveai.org/go/oneapp/kit

func main() {
    store, err := settings.OpenApp("org.example.notes", Saved{})
    if err != nil {
        log.Print(err) // the store holds the defaults and still works
    }
    err = oneapp.Run(
        oneapp.WithProject(project),
        oneapp.WithTitle("Notes"),
        oneapp.WithSize(480, 560),
        oneapp.WithRoot(func() oneui.Component { return NewMainPage(store) }),
    )
    if err != nil {
        log.Fatal(err)
    }
}
```

## Build and run

```sh
go generate ./...   # compiles templates and styles to Go, and checks them
go run .
```

Run `go generate` after you change a template, a stylesheet or a component's
fields. A misspelt field, event or CSS property is an error with file, line and
column.

While you work, `go tool oneapp run .` applies saved templates and stylesheets
to the open window. See [the oneapp command](tool.md).

## Test it

The test drives the real app without a window system:

```go
package main

import (
    "testing"

    "recursiveai.org/go/oneapp/oneapptest"
    "recursiveai.org/go/oneapp/settings"
    "recursiveai.org/go/oneui"
)

func TestAddNote(t *testing.T) {
    store, err := settings.OpenStorage(&settings.Memory{}, Saved{})
    if err != nil {
        t.Fatal(err)
    }
    app := oneapptest.New(t, func() oneui.Component { return NewMainPage(store) })

    app.Type("#draft", "Buy milk")
    app.Click("#add")

    if got := app.Text(".note"); got != "Buy milk" {
        t.Errorf("note = %q", got)
    }
    if got := len(store.Value().Notes); got != 1 {
        t.Errorf("saved %d notes", got)
    }
}
```

```sh
go test ./...
```

## Ship it

```sh
go tool oneapp install .                 # into your launcher
go tool oneapp package . --format deb    # or appimage, msix, dmg, web
```

See [Packaging](packaging.md).
