package kit

import "recursiveai.org/go/oneui"

// Popover shows a panel next to its trigger. The trigger goes in the
// "trigger" slot and the panel's content in the default slot:
//
//	<Popover Model="{PopModel()}" Width="288px">
//	  <template slot="trigger"><button>Dimensions</button></template>
//	  <label>Width <input id="width"></label>
//	</Popover>
//
// A click on the trigger toggles it, the app can open and close it through
// the Model, and the panel closes on Escape and on a press outside it. Opening moves focus to the first control in the panel (or the
// panel itself); closing with Escape returns it to the trigger.
//
// The panel is a non-modal role "dialog" placed below the trigger, aligned to
// its start, 4 px away; it flips above when it does not fit and is shifted to
// stay inside the window (see [resolve]).
type Popover struct {
	oneui.Base
	// Model is the *Overlay that holds the open state; without one the
	// popover keeps its own.
	Model *Overlay `oneui:"param"`
	// Side is "bottom" (the default), "top", "left" or "right".
	Side Side `oneui:"param"`
	// Align is "start" (the default), "center" or "end".
	Align Align `oneui:"param"`
	// SideOffset is the gap to the trigger in CSS px; 0 means 4.
	SideOffset int `oneui:"param"`
	// Width is the panel's CSS width; the default is 288px, and "auto" fits
	// the content.
	Width string `oneui:"param"`
	// Label is the panel's accessible name; ID its element id.
	Label string `oneui:"param"`
	ID    string `oneui:"param"`
	// Flush removes the panel's padding, for content that has its own.
	Flush bool `oneui:"param"`
	// NoAutoFocus leaves focus alone when the panel opens, for content that
	// moves it itself (a calendar).
	NoAutoFocus bool `oneui:"param"`

	// open mirrors the model.
	open bool

	// Set by the template, which binds the elements; do not set them.
	Anchor, Trigger, Layer oneui.ElementRef
	own                    *Overlay
	trig                   oneui.NodeID
	entry                  focusEntry
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

// widthCSS is the panel's width.
func (p *Popover) widthCSS() string {
	switch p.Width {
	case "":
		return "288px"
	case "auto":
		return "max-content"
	}
	return p.Width
}

func (p *Popover) offset() float64 {
	if p.SideOffset == 0 {
		return 4
	}
	return float64(p.SideOffset)
}

// OnMounted follows the model.
func (p *Popover) OnMounted() {
	m := modelOf(p.Model, &p.own)
	p.AtDispose(m.OnChange(p.sync))
	p.sync()
}

func (p *Popover) sync() {
	open := modelOf(p.Model, &p.own).IsOpen()
	if open == p.open {
		return
	}
	p.apply(open)
	if p.OnOpenChange != nil {
		p.OnOpenChange(open)
	}
}

func (p *Popover) apply(open bool) {
	if !open {
		p.entry = focusEntry{}
		returnFocus(p.Context(), &p.Layer, p.trig)
		setState(&p.Base, &p.open, false)
		return
	}
	p.Context().AfterCommit(p.opened)
	setState(&p.Base, &p.open, true)
	p.trig = 0
	if l, err := p.Trigger.Tabbable(); err == nil && len(l) > 0 {
		p.trig = l[0]
	}
	// A host may apply the change set that built the panel only after
	// the current event returns; measure again on its next turn.
	_, _ = p.SetTimeout(0, p.place)
}

// opened places the panel, which shows it, then moves focus into it.
func (p *Popover) opened() {
	if !p.open {
		return
	}
	p.place()
	if !p.NoAutoFocus {
		// Only a shown panel takes focus: after the commit that placed it.
		p.Context().AfterCommit(func() {
			if p.open {
				p.entry.enter(&p.Layer)
			}
		})
	}
}

func (p *Popover) place() {
	if p.open {
		placeLayer(p.Context(), &p.Anchor, &p.Layer, sideOf(p.Side, SideBottom), alignOf(p.Align, AlignStart), p.offset())
	}
}

// panelFocus completes the move into the panel where only the panel itself
// could be focused.
func (p *Popover) panelFocus(e *oneui.Event) { p.entry.focused(&p.Layer, e) }

// toggle opens a closed popover and closes an open one.
func (p *Popover) toggle() { modelOf(p.Model, &p.own).Toggle() }

// dismiss closes the popover after a press outside it.
func (p *Popover) dismiss() { modelOf(p.Model, &p.own).Hide() }

// closeToTrigger closes the popover and gives focus back to the trigger.
func (p *Popover) closeToTrigger() {
	modelOf(p.Model, &p.own).Hide()
	if p.trig != 0 {
		restoreFocus(p.Context(), p.trig)
	}
}

// layerKey closes the panel on Escape.
func (p *Popover) layerKey(e *oneui.Event) {
	if e.Key == "Escape" {
		e.PreventDefault()
		p.closeToTrigger()
	}
}

// triggerKey closes an open panel on Escape when focus is still on the trigger.
func (p *Popover) triggerKey(e *oneui.Event) {
	if e.Key == "Escape" && p.open {
		e.PreventDefault()
		p.closeToTrigger()
	}
}

func (p *Popover) isOpen() bool { return p.open }
