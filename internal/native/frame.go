package native

import (
	"image"
	"math"
	"strings"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

// Frame is the result of painting: the list to draw and what changed.
type Frame struct {
	// List is the display list of the whole page, valid until the next Paint.
	List *onerender.DisplayList
	// Damage is the changed area in device pixels, clipped to the surface.
	Damage image.Rectangle
	// Full says the whole surface must be drawn (first frame, resize).
	Full bool
	// Empty says nothing differs from the previous frame.
	Empty bool
}

type painter struct {
	cur, prev *onerender.DisplayList
	have      bool
	w, h      int
	dpr       float64
}

// Paint lays the page out and paints it. The damage is what differs from the
// previous call at the same size and scale; a different size or scale, or the
// first call, is Full.
func (d *Document) Paint() (Frame, error) {
	p := &d.p
	if p.cur == nil {
		p.cur, p.prev = onerender.NewDisplayList(), onerender.NewDisplayList()
	}
	// Updating the rendering delivers the tasks the page queued: scroll,
	// toggle and close events (HTML, "update the rendering").
	if err := d.Guard(d.page.Frame); err != nil {
		d.report(err)
	}
	d.flushCanvases()
	vw, vh := d.page.Viewport()
	dpr := d.page.DevicePixelRatio()
	w, h := int(math.Ceil(vw*dpr)), int(math.Ceil(vh*dpr))
	p.cur, p.prev = p.prev, p.cur
	// The engine keeps a list it painted before when nothing of this page
	// changed, without looking into nested documents, so a scrolled frame would
	// keep its old picture: paint such a page afresh.
	if n, _ := d.ref.Query("iframe,object,embed"); n != nil {
		p.cur.Clear()
	}
	if err := d.page.Paint(p.cur, onerender.PaintOptions{}); err != nil {
		return Frame{}, err
	}
	if d.Decorate != nil {
		d.Decorate(p.cur)
	}
	f := Frame{List: p.cur}
	surface := image.Rect(0, 0, w, h)
	if !p.have || p.w != w || p.h != h || p.dpr != dpr {
		f.Full, f.Damage = true, surface
	} else {
		var dr onerender.DamageRegion
		onerender.ComputeDamage(p.prev, p.cur, &dr)
		if dr.Empty() {
			f.Empty = true
		} else {
			f.Damage = dr.Rectangle(dpr).Intersect(surface)
			f.Empty = f.Damage.Empty()
		}
	}
	p.have, p.w, p.h, p.dpr = true, w, h, dpr
	return f, nil
}

// Resize sets the viewport in CSS pixels and the device pixel ratio.
func (d *Document) Resize(w, h, dpr float64) {
	d.page.Resize(w, h, dpr)
	d.dirty = true
}

// SetTime moves the page clock to ms and reports whether anything shows differently.
func (d *Document) SetTime(ms float64) {
	_ = d.Guard(func() { d.page.SetTime(ms) })
	d.dirty = true
}

// NextWake returns the host time in ms at which the page needs the clock
// again (animation frames, the caret), or +Inf when it is at rest.
func (d *Document) NextWake(now float64) float64 {
	if d.page.Animating() {
		return now + 16
	}
	// An animated picture on screen wakes the app when its next frame is due.
	return min(d.page.NextCaretBlinkTime(now), d.page.NextImageFrameTime())
}

func (d *Document) change(c onerender.Change) {
	if c != onerender.ChangeNone {
		d.dirty = true
	}
}

// Touch delivers one report of the touch screen: the page gets the touch
// events, the finger's pointer events and a tap's mouse events, and is panned
// (Touch Events; Pointer Events 3, touch-action).
func (d *Document) Touch(act onerender.TouchAction, points ...onerender.TouchPoint) {
	_ = d.Guard(func() { d.change(d.page.DispatchTouch(onerender.TouchInput{Action: act, Points: points})) })
	d.dirty = true
}

// Pointer delivers a pointer move, press or release at x, y (CSS px).
func (d *Document) Pointer(act onerender.PointerAction, x, y float64, button int, mods onerender.Modifiers, touch bool) {
	in := onerender.PointerInput{Action: act, X: x, Y: y, Button: button, Modifiers: mods}
	if touch {
		in.PointerType = onerender.PointerTouch
	}
	_ = d.Guard(func() { d.change(d.page.Pointer(in)) })
	d.dirty = true
}

// Wheel delivers a wheel turn; dx and dy are in CSS pixels, or in lines (notches)
// when lines is set; positive dy scrolls down.
func (d *Document) Wheel(x, y, dx, dy float64, lines bool, mods onerender.Modifiers) {
	mode := onerender.WheelPixel
	if lines {
		mode = onerender.WheelLine
	}
	_ = d.Guard(func() {
		d.change(d.page.Wheel(onerender.WheelInput{X: x, Y: y, DX: dx, DY: dy, Mode: mode, Modifiers: mods}))
	})
	d.dirty = true
}

// Key delivers a key press or release.
func (d *Document) Key(in onerender.KeyInput, down bool) {
	d.entering = down && in.Key == "Enter"
	defer func() { d.entering = false }()
	_ = d.Guard(func() {
		if down {
			d.change(d.page.KeyDown(in))
		} else {
			d.change(d.page.KeyUp(in))
		}
	})
	d.dirty = true
}

// EndComposition cancels a composition whose pre-edit string was emptied with
// nothing following.
func (d *Document) EndComposition() {
	if !d.compEnding {
		return
	}
	d.compEnding = false
	_ = d.Guard(func() { d.change(d.page.CompositionCommit("")) })
	d.dirty = true
}

// Text inserts committed text into the focused control.
func (d *Document) Text(s string) {
	d.compEnding = false
	_ = d.Guard(func() {
		// Text that arrives during a composition is what the input method
		// committed (UI Events section 5.7).
		if d.page.Composing() {
			d.change(d.page.CompositionCommit(s))
			return
		}
		d.change(d.page.InsertText(s))
	})
	d.dirty = true
}

// Composition updates the input method's pre-edit string. An input method
// empties the string both before committing it and to give it up, so an empty
// one ends the composition only at [Document.EndComposition], unless a commit
// ([Document.Text]) or a new string comes first.
func (d *Document) Composition(text string, caret int) {
	d.compEnding = text == "" && d.page.Composing()
	if text == "" {
		return
	}
	_ = d.Guard(func() {
		if !d.page.Composing() {
			d.page.CompositionStart()
		}
		d.change(d.page.CompositionUpdate(text, caret))
	})
	d.dirty = true
}

// CompositionTarget marks the clause of the open composition that the input
// method is converting, as UTF-16 offsets into the pre-edit text. The next
// [Document.Composition] forgets it.
func (d *Document) CompositionTarget(start, end int) {
	_ = d.Guard(func() { d.change(d.page.SetCompositionTarget(start, end)) })
}

// ModifiersOf converts the platform's modifier set.
func ModifiersOf(m keys.Modifiers) onerender.Modifiers {
	var r onerender.Modifiers
	if m.Has(keys.Shift) {
		r |= onerender.ModShift
	}
	if m.Has(keys.Control) {
		r |= onerender.ModControl
	}
	if m.Has(keys.Alt) {
		r |= onerender.ModAlt
	}
	if m.Has(keys.Meta) {
		r |= onerender.ModMeta
	}
	return r
}

// ButtonOf converts a platform mouse button to the DOM button number.
func ButtonOf(b event.Button) int {
	switch b {
	case event.ButtonLeft:
		return 0
	case event.ButtonMiddle:
		return 1
	case event.ButtonRight:
		return 2
	}
	return 3
}

var namedKeys = map[string]string{
	"Enter": "Enter", "NumpadEnter": "Enter", "KeypadEnter": "Enter", "Escape": "Escape", "Tab": "Tab", "Backspace": "Backspace",
	"Delete": "Delete", "Insert": "Insert", "Home": "Home", "End": "End", "PageUp": "PageUp", "PageDown": "PageDown",
	"ArrowUp": "ArrowUp", "ArrowDown": "ArrowDown", "ArrowLeft": "ArrowLeft", "ArrowRight": "ArrowRight",
	"Space": " ", "CapsLock": "CapsLock", "NumLock": "NumLock", "ScrollLock": "ScrollLock", "Pause": "Pause",
	"PrintScreen": "PrintScreen", "ContextMenu": "ContextMenu", "Menu": "ContextMenu",
	"ShiftLeft": "Shift", "ShiftRight": "Shift", "ControlLeft": "Control", "ControlRight": "Control",
	"AltLeft": "Alt", "AltRight": "Alt", "MetaLeft": "Meta", "MetaRight": "Meta",
	"Minus": "-", "Equal": "=", "BracketLeft": "[", "BracketRight": "]", "Backslash": "\\", "Semicolon": ";",
	"Quote": "'", "Backquote": "`", "Comma": ",", "Period": ".", "Slash": "/",
}

var shifted = map[string]string{"-": "_", "=": "+", "[": "{", "]": "}", "\\": "|", ";": ":", "'": "\"", "`": "~", ",": "<", ".": ">", "/": "?",
	"1": "!", "2": "@", "3": "#", "4": "$", "5": "%", "6": "^", "7": "&", "8": "*", "9": "(", "0": ")"}

// KeyValue returns the KeyboardEvent key and code for a physical key
// (UI Events, key values and code values) on a US layout; text a layout
// produces arrives separately as committed text.
func KeyValue(k keys.Key, mods keys.Modifiers) (key, code string) {
	code = k.DOMCode()
	switch {
	case strings.HasPrefix(code, "Key") && len(code) == 4:
		key = strings.ToLower(code[3:])
		if mods.Has(keys.Shift) {
			key = strings.ToUpper(key)
		}
	case strings.HasPrefix(code, "Digit") && len(code) == 6:
		key = code[5:]
		if mods.Has(keys.Shift) {
			key = shifted[key]
		}
	case strings.HasPrefix(code, "Keypad") || strings.HasPrefix(code, "Numpad"):
		rest := code[6:]
		if v, ok := namedKeys[code]; ok {
			key = v
		} else if len(rest) == 1 && rest[0] >= '0' && rest[0] <= '9' {
			key = rest
		} else {
			key = map[string]string{"Add": "+", "Subtract": "-", "Multiply": "*", "Divide": "/", "Decimal": "."}[rest]
		}
	case len(code) >= 2 && code[0] == 'F' && code[1] >= '0' && code[1] <= '9':
		key = code
	default:
		if v, ok := namedKeys[code]; ok {
			key = v
			if mods.Has(keys.Shift) {
				if s, ok := shifted[v]; ok {
					key = s
				}
			}
		} else {
			key = "Unidentified"
		}
	}
	return key, code
}
