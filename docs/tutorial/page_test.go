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
