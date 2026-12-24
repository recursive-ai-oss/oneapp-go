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
