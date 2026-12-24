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
