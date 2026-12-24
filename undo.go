package oneapp

import (
	"fmt"
	"strings"

	"recursiveai.org/go/oneapp/undo"
	"recursiveai.org/go/oneplatform/menu"
)

// UndoHistory returns the window's history of the app's own edits, making one
// on first use. With a history in place Ctrl+Z, Ctrl+Shift+Z and Ctrl+Y
// (Command+Z and Command+Shift+Z on macOS) run it, unless a listener of the
// page cancels the key or the focused field has typing of its own to undo. It
// must be used on the UI goroutine.
func (w *Window) UndoHistory() *undo.History {
	if w.history == nil {
		w.history = &undo.History{}
	}
	return w.history
}

// SetUndoHistory gives the window a history, to share one between windows or
// to follow the open document. nil takes it away.
func (w *Window) SetUndoHistory(h *undo.History) { w.history = h }

// UndoMenuItems returns the two Edit menu rows, "Undo" and "Redo" followed by
// the step's label and greyed when there is none, for a menu bar or
// [Window.ShowMenu]. Their IDs are [MenuItemUndo] and [MenuItemRedo], which the
// window answers itself. The labels are as things stand now: give the menu
// again when the history changes (undo.History.OnChange).
func (w *Window) UndoMenuItems() []menu.Item {
	h := w.UndoHistory()
	row := func(id, name, label string, can bool, shortcut string) menu.Item {
		if label != "" {
			name += " " + strings.ReplaceAll(label, "&", "&&")
		}
		return menu.Item{ID: id, Label: name, Shortcut: shortcut, Disabled: !can}
	}
	return []menu.Item{
		row(MenuItemUndo, "Undo", h.UndoLabel(), h.CanUndo(), "Ctrl+Z"),
		row(MenuItemRedo, "Redo", h.RedoLabel(), h.CanRedo(), "Ctrl+Shift+Z"),
	}
}

// RunUndo does what the undo keys do (the redo keys when redo is set): the
// focused field's own typing history comes first, then the window's. It
// reports whether anything was undone or redone.
func (w *Window) RunUndo(redo bool) (bool, error) {
	p := w.doc.Page()
	if fieldU, fieldR := w.fieldHistory(); redo && fieldR {
		p.Redo()
		w.repaint()
		return true, nil
	} else if !redo && fieldU {
		p.Undo()
		w.repaint()
		return true, nil
	}
	return w.runHistory(redo)
}

// fieldHistory says what the focused field or editing host can undo and redo.
func (w *Window) fieldHistory() (canUndo, canRedo bool) {
	if k := w.focusedTarget().kind; k != "field" && k != "editable" {
		return false, false
	}
	p := w.doc.Page()
	return p.CanUndo(), p.CanRedo()
}

func (w *Window) runHistory(redo bool) (done bool, err error) {
	if w.history == nil {
		return false, nil
	}
	// The app's commands run here: a panic in one must not end the window.
	w.app.guard(FaultEventHandler, func() {
		if redo {
			done, err = w.history.Redo()
		} else {
			done, err = w.history.Undo()
		}
	})
	if done {
		w.repaint()
	}
	return done, err
}

// undoFailed reports a command that failed under the keys, which have no
// caller to return to.
func (w *Window) undoFailed(err error) {
	if err != nil {
		w.errs = append(w.errs, fmt.Errorf("oneapp: undo: %w", err))
	}
}
