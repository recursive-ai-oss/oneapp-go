# Testing

`oneapptest` runs the whole app headless on the test's goroutine: no window, no
GPU, no sound.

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

`Click`, `Type` and `Press` act as a person would and fail the test when the
element is missing or covered. `Settle` runs what goroutines have posted. `In`
selects another window, `Notifications` lists what the app raised, and
`Compare` compares captures with a tolerance.

Pure logic (router, undo, settings, locale) needs no app at all;
`settings.Memory` keeps settings in memory. A component alone can be tested with
`oneui/oneuitest`.
