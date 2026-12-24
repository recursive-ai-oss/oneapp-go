# Events, forms and drag and drop

`on:click="Name"` calls a method of the component; a method may take a
`*oneui.Event`, which carries the DOM's fields. `<window>` and `<document>`
listen wherever focus is.

```go
package gallery

import (
    "strings"

    "recursiveai.org/go/oneui"
)

// DropBox takes dropped text and files.
type DropBox struct {
    oneui.Base
    // Got lists what arrived.
    Got string `oneui:"state"`
}

// Over accepts the drag: without PreventDefault nothing can be dropped.
func (d *DropBox) Over(e *oneui.Event) { e.PreventDefault() }

// Drop reads the dropped text, or the names of the dropped files.
func (d *DropBox) Drop(e *oneui.Event) {
    e.PreventDefault()
    if e.DataTransfer == nil {
        return
    }
    if files := e.DataTransfer.Files; len(files) > 0 {
        var names []string
        for _, f := range files {
            names = append(names, f.Name)
        }
        d.SetGot(strings.Join(names, ", "))
        return
    }
    d.SetGot(e.DataTransfer.Data("text/plain"))
}

// Keys runs on keydown anywhere in the window.
func (d *DropBox) Keys(e *oneui.Event) {
    if e.Key == "Escape" {
        d.SetGot("")
    }
}
```

```html
<window on:keydown="Keys" />
<div id="drop" class="drop" on:dragover="Over" on:drop="Drop">Drop text or files here</div>
<p>{Got}</p>
```

`PreventDefault` and `StopPropagation` work as on the web.

## Drops from other programs

The drag events above receive drags from other programs. For the files alone,
without a handler in the page, use `Window.OnFilesDropped`.
`Window.CanAcceptDrops` says whether the window system delivers them.

## Forms

A submitted form that no handler cancelled goes to
`oneapp.WithFormSubmit`, with its entries and files. The app's page does not
navigate.

## Controls that need the system

File inputs open the system's file dialog. Text fields have undo, an edit menu
on right click (`WithContextMenu`), input methods and spell checking.

- **Spelling** uses the system's checker on Windows and macOS and installed
  Hunspell dictionaries on Linux. `WithSpellcheckLanguage` sets the language of
  text that names none; `App.SpellcheckStatus` says why nothing is marked.
- **Autofill** reaches the system on Windows and macOS. Name fields with the
  `autocomplete` attribute. On Linux there is no system service to fill them.
  `Window.AutofillFields` and `Window.Fill` are the same route for your own
  code.

`Window.SelectedText` returns what the person selected in the page.
