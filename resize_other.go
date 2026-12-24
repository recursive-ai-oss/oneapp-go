//go:build !darwin

package oneapp

// drawWhileResizing has nothing to do: the loop keeps turning during a resize.
func (w *Window) drawWhileResizing() {}
