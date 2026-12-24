package native

import "recursiveai.org/go/onerender"

// SetMedia changes the media features the page is evaluated against; rules
// gated by them restyle and the document, focus and scroll positions stay.
func (d *Document) SetMedia(m onerender.MediaFeatures) {
	_ = d.Guard(func() { d.page.SetMedia(m) })
	d.dirty = true
}

// WheelConsumed delivers a wheel turn the host took for itself (page zoom):
// the page's listeners hear it, and nothing scrolls.
func (d *Document) WheelConsumed(x, y, dx, dy float64, lines bool, mods onerender.Modifiers) {
	mode := onerender.WheelPixel
	if lines {
		mode = onerender.WheelLine
	}
	_ = d.Guard(func() {
		d.change(d.page.Wheel(onerender.WheelInput{X: x, Y: y, DX: dx, DY: dy, Mode: mode, Modifiers: mods, HostConsumed: true}))
	})
	d.dirty = true
}

// SetInputDevices tells the page which kinds of pointing device there are,
// which the any-pointer and any-hover media features answer from.
func (d *Document) SetInputDevices(in onerender.InputDevices) {
	_ = d.Guard(func() { d.page.SetInputDevices(in) })
	d.dirty = true
}
