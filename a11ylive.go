package oneapp

// Live regions (WAI-ARIA 1.2) in the accessibility tree: the object
// attributes of the ARIA in AT-SPI mapping, and an announcement when what a
// region says changes.

import (
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneui/dom"
)

type liveRegion struct {
	id            a11y.NodeID
	text          string
	live          string // "off", "polite" or "assertive"
	alert         bool
	atomic, quiet bool // quiet: the region is busy
}

// liveOf reads an element as a live region; ok is false for other elements.
func liveOf(d *dom.Document, n *dom.Node) (r liveRegion, attrs map[string]string, ok bool) {
	role := d.Role(n)
	r.live = attr(n, "aria-live")
	r.atomic = attr(n, "aria-atomic") == "true"
	switch role { // the roles' implied values
	case "alert":
		r.alert, r.atomic = true, attr(n, "aria-atomic") != "false"
		if r.live == "" {
			r.live = "assertive"
		}
	case "status":
		r.atomic = attr(n, "aria-atomic") != "false"
		if r.live == "" {
			r.live = "polite"
		}
	case "log":
		if r.live == "" {
			r.live = "polite"
		}
	}
	if r.live != "off" && r.live != "polite" && r.live != "assertive" {
		return r, nil, false
	}
	r.id = a11y.NodeID(n.ID())
	r.quiet = attr(n, "aria-busy") == "true"
	attrs = map[string]string{"live": r.live}
	if r.atomic {
		attrs["atomic"] = "true"
	}
	if v := attr(n, "aria-relevant"); v != "" {
		attrs["relevant"] = v
	}
	if r.quiet {
		attrs["busy"] = "true"
	}
	return r, attrs, true
}

// announceLive tells assistive technology what changed in the live regions
// since the last call.
func (w *Window) announceLive(now []liveRegion) {
	first := w.live == nil
	prev := w.live
	w.live = make(map[a11y.NodeID]string, len(now))
	for _, r := range now {
		w.live[r.id] = r.text
		old, seen := prev[r.id]
		// A region that appears with content is announced only when it is an
		// alert.
		if first || old == r.text || !seen && !r.alert {
			continue
		}
		offset, removed, added := textChange(old, r.text)
		w.bridge.Notify(a11y.Notification{Kind: a11y.NotifyText, Node: r.id, Offset: offset, Removed: removed, Text: added})
		if r.live == "off" || r.quiet || added == "" {
			continue
		}
		if r.atomic {
			added = r.text
		}
		w.bridge.Notify(a11y.Notification{Kind: a11y.NotifyLiveRegion, Node: r.id, Text: added})
	}
}

// textChange is the one stretch in which b differs from a: its offset in
// runes, what a had there and what b has.
func textChange(a, b string) (offset int, removed, added string) {
	x, y := []rune(a), []rune(b)
	for offset < len(x) && offset < len(y) && x[offset] == y[offset] {
		offset++
	}
	tail := 0
	for tail < len(x)-offset && tail < len(y)-offset && x[len(x)-1-tail] == y[len(y)-1-tail] {
		tail++
	}
	return offset, string(x[offset : len(x)-tail]), string(y[offset : len(y)-tail])
}
