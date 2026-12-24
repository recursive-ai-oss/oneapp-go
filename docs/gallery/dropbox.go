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
