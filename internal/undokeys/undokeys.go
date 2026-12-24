// Package undokeys reads the chords that run an undo history.
package undokeys

import "strings"

// Shortcut is what a key chord asks of a history.
type Shortcut int

// The answers of [Match].
const (
	None Shortcut = iota
	UndoChord
	RedoChord
)

// String is "None", "Undo" or "Redo".
func (s Shortcut) String() string {
	switch s {
	case UndoChord:
		return "Undo"
	case RedoChord:
		return "Redo"
	}
	return "None"
}

// Match reads a key as the DOM names it with its modifiers: Ctrl+Z undoes and
// Ctrl+Shift+Z or Ctrl+Y redoes; on macOS (mac) they are Command+Z and
// Command+Shift+Z.
func Match(key string, ctrl, meta, shift, alt, mac bool) Shortcut {
	command, other := ctrl, meta
	if mac {
		command, other = meta, ctrl
	}
	if !command || other || alt {
		return None
	}
	switch strings.ToLower(key) {
	case "z":
		if shift {
			return RedoChord
		}
		return UndoChord
	case "y":
		if !shift && !mac {
			return RedoChord
		}
	}
	return None
}

// Hint is the chord as a menu shows it, empty for [None].
func (s Shortcut) Hint(mac bool) string {
	prefix := "Ctrl+"
	if mac {
		prefix = "Cmd+"
	}
	switch s {
	case UndoChord:
		return prefix + "Z"
	case RedoChord:
		return prefix + "Shift+Z"
	}
	return ""
}
