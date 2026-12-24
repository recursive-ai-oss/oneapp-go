package native

import "recursiveai.org/go/onerender"

// Pen delivers a stylus move, press or release at x, y (CSS px). Pressure is
// 0 to 1, 0 where the device gives none.
func (d *Document) Pen(act onerender.PointerAction, x, y float64, button int, mods onerender.Modifiers, pressure float64) {
	in := onerender.PointerInput{Action: act, X: x, Y: y, Button: button, Modifiers: mods, PointerType: onerender.PointerPen, Pressure: pressure}
	_ = d.Guard(func() { d.change(d.page.Pointer(in)) })
	d.dirty = true
}

// Dispatch sends an event the host raises itself (page visibility, printing)
// to a node of the page, including onerender.NodeWindow and NodeDocument.
func (d *Document) Dispatch(target onerender.NodeID, ev *onerender.Event) {
	_ = d.Guard(func() { d.page.DispatchEvent(target, ev) })
	d.dirty = true
}

// DroppedPaths returns the paths of the files a drop or a paste carries, in the
// order its DataTransfer lists them; a page has no paths of its own.
func (d *Document) DroppedPaths() []string { return d.dropped }

// SetDroppedPaths is for the host that delivers the drop or reads the
// clipboard for a paste.
func (d *Document) SetDroppedPaths(paths []string) { d.dropped = paths }
