package oneapp

import (
	"fmt"

	"recursiveai.org/go/oneplatform"
)

// ProgressState is how a window's taskbar button shows progress.
type ProgressState = oneplatform.ProgressState

// The progress states.
const (
	ProgressNone          = oneplatform.ProgressNone
	ProgressIndeterminate = oneplatform.ProgressIndeterminate
	ProgressNormal        = oneplatform.ProgressNormal
	ProgressError         = oneplatform.ProgressError
	ProgressPaused        = oneplatform.ProgressPaused
)

var progressNames = [...]string{"none", "indeterminate", "normal", "error", "paused"}

// taskbarState is what a window asked its taskbar button to show.
type taskbarState struct {
	Progress ProgressState
	Fraction float64 // 0 to 1
	Badge    int     // 0 is no badge
}

// SetTaskbarProgress shows progress on the window's taskbar button, dock tile
// or launcher. A headless app remembers it.
func (w *Window) SetTaskbarProgress(p ProgressState, fraction float64) error {
	if p > ProgressPaused || !(fraction >= 0 && fraction <= 1) {
		return fmt.Errorf("%w: taskbar progress", ErrOutOfRange)
	}
	if !w.app.cfg.Headless {
		if err := w.plat.SetTaskbarProgress(p, fraction); err != nil {
			return fmt.Errorf("oneapp: taskbar progress: %w", err)
		}
	}
	w.taskbar.Progress, w.taskbar.Fraction = p, fraction
	return nil
}

// SetBadgeCount shows a number on the window's taskbar button; 0 removes it.
func (w *Window) SetBadgeCount(n int) error {
	if n < 0 {
		return fmt.Errorf("%w: a badge of %d", ErrOutOfRange, n)
	}
	if !w.app.cfg.Headless {
		if err := w.plat.SetBadgeCount(n); err != nil {
			return fmt.Errorf("oneapp: badge: %w", err)
		}
	}
	w.taskbar.Badge = n
	return nil
}
