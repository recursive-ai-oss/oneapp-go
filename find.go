package oneapp

import "recursiveai.org/go/onerender"

// FindState is what a window's find bar holds.
type FindState struct {
	// Open reports whether the find bar is showing.
	Open bool
	// Query is the text searched for.
	Query string
	// Count is the number of matches, and Active the index of the highlighted
	// one, -1 when there is none.
	Count, Active int
}

// OpenFind opens the window's find bar and gives it the keyboard, keeping the
// text it already holds. Like the other find methods it must run on the UI
// goroutine, and it works whether or not the find key is on.
func (w *Window) OpenFind() {
	if !w.closed {
		w.openFind()
	}
}

// SetFindQuery opens the find bar, puts query in it and searches for it.
func (w *Window) SetFindQuery(query string) {
	w.OpenFind()
	if f := w.text.find; f != nil {
		w.findSet(f, query)
	}
}

// FindNext highlights the next match, going round at the end. It reports false
// when the bar is closed or nothing matches.
func (w *Window) FindNext() bool { return w.findMove(true) }

// FindPrevious is [Window.FindNext] backwards.
func (w *Window) FindPrevious() bool { return w.findMove(false) }

func (w *Window) findMove(forward bool) bool {
	if count, _ := w.findStatus(); count == 0 {
		return false
	}
	w.findStep(w.text.find, forward)
	return true
}

// CloseFind closes the find bar and removes its highlights.
func (w *Window) CloseFind() { w.closeFind() }

// Find returns what the find bar holds.
func (w *Window) Find() FindState {
	count, active := w.findStatus()
	s := FindState{Count: count, Active: active}
	if f := w.text.find; f != nil {
		s.Open, s.Query = true, f.query
	}
	return s
}

// SelectedText returns the text selected in the page as it is shown: white
// space collapsed and unselectable text left out. A text field's own selection
// is not part of it. It must run on the UI goroutine.
func (w *Window) SelectedText() string { return w.doc.Page().SelectedText() }

// NotifyLanguageChanged raises the languagechange event at the window of every
// page, for an app that has switched its language. It is safe from any
// goroutine.
func (a *App) NotifyLanguageChanged() {
	a.Post(func() {
		for _, w := range a.Windows() {
			w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "languagechange", Trusted: true})
		}
	})
}
