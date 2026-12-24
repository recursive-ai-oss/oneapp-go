// Package undo is the undo and redo history of one document: what the app
// itself keeps, such as list items or a drawing. A text field's own typing
// history is the field's.
//
// The history holds pairs of "take it back" and "do it again" and has no user
// interface of its own. A native window runs it from the keys and Edit menu
// rows (oneapp.Window.UndoHistory). Make a change and record it with
// [History.Apply] and [Func] or [Value]; record one already made with
// [History.Record].
//
// A History is not safe for concurrent use: keep it on the goroutine that
// owns the document.
package undo

import (
	"slices"

	"recursiveai.org/go/oneapp/internal/listen"
)

// DefaultLimit is how many steps a History keeps until [History.SetLimit].
const DefaultLimit = 100

// Command is one edit that can be taken back and made again. An error leaves
// the step where it was.
type Command interface {
	// Label names the step, to follow "Undo" or "Redo" in a menu.
	Label() string
	Undo() error
	Redo() error
}

// Merger is a [Command] that can take a following edit into itself, so that
// both are one step: typing a word rather than each letter.
type Merger interface {
	Command
	// Merge reports whether next became part of this step.
	Merge(next Command) bool
}

type funcs struct {
	label      string
	redo, undo func()
}

func (f funcs) Label() string { return f.label }
func (f funcs) Redo() error   { f.redo(); return nil }
func (f funcs) Undo() error   { f.undo(); return nil }

// Func makes a command of two functions.
func Func(label string, redo, undo func()) Command { return funcs{label, redo, undo} }

type value[T any] struct {
	label, key    string
	before, after T
	set           func(T)
}

// Value is the edit of one value from before to after through set. Edits with
// the same key, when it is not empty, merge into one step.
func Value[T any](label string, before, after T, set func(T), key string) Command {
	return &value[T]{label, key, before, after, set}
}

func (v *value[T]) Label() string { return v.label }
func (v *value[T]) Redo() error   { v.set(v.after); return nil }
func (v *value[T]) Undo() error   { v.set(v.before); return nil }

func (v *value[T]) Merge(next Command) bool {
	n, ok := next.(*value[T])
	if !ok || v.key == "" || n.key != v.key {
		return false
	}
	v.after = n.after
	return true
}

// group is several edits as one step.
type group struct {
	label    string
	commands []Command
}

func (g *group) Label() string { return g.label }

func (g *group) Undo() error {
	for i := len(g.commands) - 1; i >= 0; i-- {
		if err := g.commands[i].Undo(); err != nil {
			// Put back what was already undone, so the step stays whole.
			for _, c := range g.commands[i+1:] {
				_ = c.Redo()
			}
			return err
		}
	}
	return nil
}

func (g *group) Redo() error {
	for i, c := range g.commands {
		if err := c.Redo(); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = g.commands[j].Undo()
			}
			return err
		}
	}
	return nil
}

// step is a command on a stack. Its id names the state the document is in
// once the step is done.
type step struct {
	c  Command
	id uint64
}

// History is the undo and redo history of one document. The zero value is
// empty and ready.
type History struct {
	done, undone []step // the newest last
	base, clean  uint64 // state ids: under the oldest step, and saved
	last         uint64 // the newest id handed out
	limit        int
	sealed       bool
	replaying    bool
	open         []*group // the groups begun and not ended
	subs         listen.List[func()]
}

// OnChange registers fn to run after the history changes. A group raises it
// once, when the outermost ends.
// The returned function removes it.
func (h *History) OnChange(fn func()) (remove func()) {
	return h.subs.Add(fn)
}

func (h *History) changed() {
	for fn := range h.subs.All() {
		fn()
	}
}

// Apply makes a change by calling c.Redo and records it unless that failed.
func (h *History) Apply(c Command) error {
	if err := c.Redo(); err != nil {
		return err
	}
	h.Record(c)
	return nil
}

// Record adds a change that has already been made. It discards the redo list.
// A change recorded while the history is undoing or redoing is ignored, so
// that replaying never adds to it.
func (h *History) Record(c Command) {
	if h.replaying || c == nil {
		return
	}
	if n := len(h.open); n > 0 {
		h.open[n-1].commands = append(h.open[n-1].commands, c)
		return
	}
	h.undone = nil
	// Never merge into the saved step: the change would not show as one.
	if n := len(h.done); n > 0 && !h.sealed && h.done[n-1].id != h.clean {
		if m, ok := h.done[n-1].c.(Merger); ok && m.Merge(c) {
			h.changed()
			return
		}
	}
	h.last++
	h.done = append(h.done, step{c, h.last})
	h.sealed = false
	h.trim()
	h.changed()
}

func (h *History) trim() {
	if n := len(h.done) - h.Limit(); n > 0 {
		h.base = h.done[n-1].id
		h.done = slices.Delete(h.done, 0, n)
	}
}

// Group begins a step made of every change recorded until the returned
// function is called:
//
//	defer h.Group("Paste")()
//
// Groups nest. A group with no changes records nothing. Undo and redo are
// unavailable while one is open.
func (h *History) Group(label string) (end func()) {
	g := &group{label: label}
	h.open = append(h.open, g)
	ended := false
	return func() {
		i := slices.Index(h.open, g)
		if ended || i < 0 {
			return
		}
		ended = true
		// Ending an outer group ends those left open inside it.
		for n := len(h.open) - 1; n > i; n-- {
			h.open[n-1].commands = append(h.open[n-1].commands, h.open[n].commands...)
			h.open = h.open[:n]
		}
		h.open = h.open[:i]
		if len(g.commands) == 0 {
			return
		}
		h.Record(g)
		if len(h.open) == 0 {
			h.sealed = true
		}
	}
}

// Undo takes back the newest step. It reports false when there is none.
func (h *History) Undo() (bool, error) {
	return h.replay(&h.done, &h.undone, Command.Undo, h.CanUndo())
}

// Redo makes the step last undone again. It reports false when there is none.
func (h *History) Redo() (bool, error) {
	return h.replay(&h.undone, &h.done, Command.Redo, h.CanRedo())
}

func (h *History) replay(from, to *[]step, run func(Command) error, can bool) (bool, error) {
	if !can {
		return false, nil
	}
	s := (*from)[len(*from)-1]
	h.replaying = true
	defer func() { h.replaying = false }()
	if err := run(s.c); err != nil {
		return false, err
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, s)
	h.sealed = true
	h.changed()
	return true, nil
}

// Replaying reports whether an undo or redo is running.
func (h *History) Replaying() bool { return h.replaying }

// Seal keeps the next change from merging into the newest step: call it when
// the caret moves or another field gets the focus.
func (h *History) Seal() { h.sealed = true }

// CanUndo reports whether there is a step to take back.
func (h *History) CanUndo() bool { return len(h.done) > 0 && len(h.open) == 0 && !h.replaying }

// CanRedo reports whether there is an undone step to make again.
func (h *History) CanRedo() bool { return len(h.undone) > 0 && len(h.open) == 0 && !h.replaying }

// UndoLabel is the label of the step Undo would take back, or empty.
func (h *History) UndoLabel() string { return label(h.done, h.CanUndo()) }

// RedoLabel is the label of the step Redo would make, or empty.
func (h *History) RedoLabel() string { return label(h.undone, h.CanRedo()) }

func label(s []step, can bool) string {
	if !can {
		return ""
	}
	return s[len(s)-1].c.Label()
}

// Len is the number of steps that can be undone and redone.
func (h *History) Len() (undo, redo int) { return len(h.done), len(h.undone) }

// Limit is the most steps the history keeps.
func (h *History) Limit() int {
	if h.limit <= 0 {
		return DefaultLimit
	}
	return h.limit
}

// SetLimit sets the most steps kept, dropping the oldest at once; n below one
// restores [DefaultLimit].
func (h *History) SetLimit(n int) {
	h.limit = n
	h.trim()
	h.changed()
}

// MarkClean records that the document is saved as it now is.
func (h *History) MarkClean() {
	h.clean, h.sealed = h.state(), true
	h.changed()
}

// IsClean reports whether the document is as it was last saved (or, before any
// save, as it began). Undoing back to that state makes it clean again.
func (h *History) IsClean() bool {
	for _, g := range h.open {
		if len(g.commands) > 0 {
			return false
		}
	}
	return h.state() == h.clean
}

func (h *History) state() uint64 {
	if n := len(h.done); n > 0 {
		return h.done[n-1].id
	}
	return h.base
}

// Clear forgets every step and counts the document as saved, as for a newly
// opened one.
func (h *History) Clear() {
	h.done, h.undone, h.open = nil, nil, nil
	h.base, h.clean, h.sealed = 0, 0, false
	h.changed()
}
