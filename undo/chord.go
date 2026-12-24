package undo

import (
	"strings"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// Chord reads a key event as the chord that runs a history: Ctrl or Command
// with Z undoes, with Shift it redoes, and Ctrl+Y redoes too. ok is false for
// every other key.
//
// A native window already runs [History] from these keys once it has one
// (oneapp.Window.UndoHistory). A component with a history of its own, which
// must work in a browser too, calls Chord from its keydown handler and cancels
// the keys it takes, so no window runs them a second time:
//
//	func (p *Page) Key(e *oneui.Event) {
//		if redo, ok := undo.Chord(e); ok {
//			e.PreventDefault()
//			...
//		}
//	}
//
// Put the handler around what the history edits, not around text fields, whose
// typing has an undo history of its own.
func Chord(e *oneui.Event) (redo, ok bool) {
	ctrl := e.Modifiers&changeset.ModControl != 0
	shift := e.Modifiers&changeset.ModShift != 0
	if ctrl == (e.Modifiers&changeset.ModMeta != 0) || e.Modifiers&changeset.ModAlt != 0 {
		return false, false
	}
	switch strings.ToLower(e.Key) {
	case "z":
		return shift, true
	case "y":
		if ctrl && !shift {
			return true, true
		}
	}
	return false, false
}
