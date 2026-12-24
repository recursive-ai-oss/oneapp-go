package kit

import (
	"time"

	"recursiveai.org/go/oneui"
)

// Tooltip describes the element in its default slot with a small bubble. The
// bubble shows after the pointer has rested on the element for DelayMs, or at
// once when the element takes keyboard focus, and goes when the pointer or
// focus leaves or Escape is pressed. It has role "tooltip"; give it an ID and
// set aria-describedby of the described element to it.
//
// The bubble sits above the element, centred, 4 px away, and flips below when
// there is no room above. The delay runs on the host's clock.
type Tooltip struct {
	oneui.Base
	// Text is the bubble's text.
	Text string `oneui:"param"`
	// ID is the bubble's element id.
	ID string `oneui:"param"`
	// Side is "top" (the default), "bottom", "left" or "right"; Align is
	// "center" (the default), "start" or "end".
	Side  Side  `oneui:"param"`
	Align Align `oneui:"param"`
	// DelayMs is the hover delay in milliseconds; 0 means 100, a negative
	// value shows the bubble at once.
	DelayMs int `oneui:"param"`

	// open is true while the bubble shows.
	// Disabled keeps the bubble from showing and hides a shown one.
	Disabled bool `oneui:"param"`

	open bool

	// Set by the template, which binds the elements; do not set them.
	Anchor, Layer oneui.ElementRef
	timer         *oneui.Timer
}

// enter starts the delay before the bubble shows.
func (t *Tooltip) enter() {
	if t.Disabled || t.open || t.timer != nil {
		return
	}
	d := t.DelayMs
	if d == 0 {
		d = 100
	}
	if d < 0 {
		t.show()
		return
	}
	tm, err := t.SetTimeout(time.Duration(d)*time.Millisecond, func() { t.timer = nil; t.show() })
	if err != nil {
		// No clock: show at once rather than never.
		t.show()
		return
	}
	t.timer = tm
}

func (t *Tooltip) show() {
	if t.open || t.Disabled {
		return
	}
	setState(&t.Base, &t.open, true)
	_, _ = t.SetTimeout(0, t.shown)
}

func (t *Tooltip) shown() {
	if !t.open {
		return
	}
	placeLayer(t.Context(), &t.Anchor, &t.Layer, sideOf(t.Side, SideTop), alignOf(t.Align, AlignCenter), 4)
}

// leave cancels a pending bubble and hides a shown one.
func (t *Tooltip) leave() {
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	setState(&t.Base, &t.open, false)
}

// key hides the bubble on Escape.
func (t *Tooltip) key(e *oneui.Event) {
	if e.Key == "Escape" && (t.open || t.timer != nil) {
		t.leave()
	}
}

// shown reports whether the bubble is on screen.
func (t *Tooltip) isShown() bool { return t.open && !t.Disabled }
