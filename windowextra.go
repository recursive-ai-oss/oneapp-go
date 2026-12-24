package oneapp

import (
	"strings"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// windowExtra is the state of a window's own behaviour over its page: element
// fullscreen, title bar regions.
type windowExtra struct {
	fsNode    changeset.NodeID // the element shown fullscreen, or 0
	fsEntered bool             // the window system has agreed

	titleBarMoves, edgeResizes, titleBarToggles int
	lastTitlePress                              time.Time
	swallowUp                                   bool // the release belongs to the frame, not the page
	taskbar                                     taskbarState
	menu                                        menuBar
}

// intercept gives the window's own behaviour the first look at an event and
// reports whether it took it from the page.
func (w *Window) intercept(ev event.Event) bool {
	switch e := ev.(type) {
	case event.Resize:
		w.checkFullscreen()
	case event.Key:
		return e.Down && w.interceptKey(e)
	case event.PointerButton:
		return w.interceptButton(e)
	}
	return false
}

func (w *Window) interceptButton(e event.PointerButton) bool {
	x, y := float64(e.X), float64(e.Y)
	if e.Pointer != event.PointerMouse {
		return false
	}
	if !e.Down {
		taken := w.swallowUp
		w.swallowUp = false
		return taken
	}
	// The page's own units: window units divided by its zoom.
	z := w.pageScale()
	px, py := x/z, y/z
	if e.Button == event.ButtonRight && w.spec.Decorations == DecorationsNone &&
		w.doc.Page().AppRegionAt(px, py) == onerender.AppRegionDrag {
		// A window without a frame still has the system's window menu.
		w.swallowUp = true
		w.plat.ShowWindowMenu(int(x), int(y))
		return true
	}
	if e.Button != event.ButtonLeft {
		return false
	}
	if edge, ok := w.frameEdge(px, py); ok {
		w.edgeResizes++
		w.swallowUp = true
		w.plat.StartResize(edge)
		return true
	}
	if w.doc.Page().AppRegionAt(px, py) != onerender.AppRegionDrag {
		return false
	}
	w.swallowUp = true
	// A second press soon after the first maximizes or restores, as on a
	// title bar; a window of fixed size only moves.
	if !w.spec.NotResizable && time.Since(w.lastTitlePress) < 400*time.Millisecond {
		w.lastTitlePress = time.Time{}
		w.titleBarToggles++
		if w.plat.Maximized() {
			w.plat.Restore()
		} else {
			w.plat.Maximize()
		}
		return true
	}
	w.lastTitlePress = time.Now()
	w.titleBarMoves++
	w.plat.StartMove()
	return true
}

// frameEdge finds the resize edge under a point of a window with no frame.
func (w *Window) frameEdge(x, y float64) (oneplatform.ResizeEdge, bool) {
	const grip = 4
	if w.spec.Decorations != DecorationsNone || w.spec.NotResizable || w.role != RoleToplevel || w.plat.Maximized() || w.plat.Fullscreen() {
		return 0, false
	}
	vw, vh := w.doc.Page().Viewport()
	left, right, top, bottom := x < grip, x >= vw-grip, y < grip, y >= vh-grip
	switch {
	case top && left:
		return oneplatform.EdgeTop | oneplatform.EdgeLeft, true
	case top && right:
		return oneplatform.EdgeTop | oneplatform.EdgeRight, true
	case bottom && left:
		return oneplatform.EdgeBottom | oneplatform.EdgeLeft, true
	case bottom && right:
		return oneplatform.EdgeBottom | oneplatform.EdgeRight, true
	case left:
		return oneplatform.EdgeLeft, true
	case right:
		return oneplatform.EdgeRight, true
	case top:
		return oneplatform.EdgeTop, true
	case bottom:
		return oneplatform.EdgeBottom, true
	}
	return 0, false
}

func (w *Window) interceptKey(e event.Key) bool {
	k, c := native.KeyValue(e.Key, e.Modifiers)
	mods := native.ModifiersOf(e.Modifiers)
	in := onerender.KeyInput{Key: k, Code: c, Modifiers: mods, Repeat: e.Repeat}
	ctrl, alt, shift := mods&onerender.ModControl != 0, mods&onerender.ModAlt != 0, mods&onerender.ModShift != 0
	switch {
	case e.Key == keys.KeyEscape && w.fsNode != 0:
		w.ExitFullscreen()
		return true
	case e.Key == keys.KeyInsert && shift != ctrl && !alt:
		// Shift+Insert pastes and Ctrl+Insert copies, as on every desktop.
		w.doc.Key(in, true)
		if err := w.doc.Guard(func() {
			if shift {
				w.doc.Page().Paste()
			} else {
				w.doc.Page().Copy()
			}
		}); err != nil {
			w.errs = append(w.errs, err)
		}
		w.doc.MarkDirty()
		return true
	case alt && utf8.RuneCountInString(k) == 1:
		if id := w.accessKeyTarget(k); id != onerender.NoNode {
			w.doc.Key(in, true)
			w.activateAccessKey(id)
			return true
		}
	}
	return false
}

// accessKeyTarget finds the element whose accesskey attribute names the key
// (HTML, the accesskey attribute).
func (w *Window) accessKeyTarget(key string) onerender.NodeID {
	ns, err := w.doc.Ref().QueryAll("[accesskey]")
	if err != nil {
		return onerender.NoNode
	}
	for _, n := range ns {
		for _, k := range strings.Fields(n.Attributes()["accesskey"]) {
			if strings.EqualFold(k, key) {
				return w.doc.PageID(n.ID())
			}
		}
	}
	return onerender.NoNode
}

func (w *Window) activateAccessKey(id onerender.NodeID) {
	p := w.doc.Page()
	n := w.doc.Ref().Node(w.doc.NodeOf(id))
	text := n != nil && isTextControl(n.Tag(), n.Attributes()["type"])
	if err := w.doc.Guard(func() {
		p.Focus(id, onerender.FocusOptions{})
		if !text {
			p.Activate(id)
		}
	}); err != nil {
		w.errs = append(w.errs, err)
	}
	w.doc.MarkDirty()
}

// RequestFullscreen makes the window fullscreen for element n and fires a
// bubbling fullscreenchange at it once the window system agrees, or
// fullscreenerror when it does not within five seconds. Escape leaves
// fullscreen again. Call it on the UI goroutine.
func (w *Window) RequestFullscreen(n changeset.NodeID) {
	if w.closed || w.doc.PageID(n) == onerender.NoNode {
		return
	}
	w.fsNode, w.fsEntered = n, false
	w.plat.SetFullscreen(true)
	// A system that animates the change reports it when it ends.
	w.awaitFullscreen(n, 100)
}

// ExitFullscreen leaves the fullscreen an element asked for. It does nothing
// when no element did.
func (w *Window) ExitFullscreen() {
	if w.fsNode == 0 {
		return
	}
	w.plat.SetFullscreen(false)
	n := w.fsNode
	w.fsNode, w.fsEntered = 0, false
	w.app.sched.Schedule(0, func() { w.fireFullscreen(n, "fullscreenchange") })
}

// FullscreenElement returns the element the window is fullscreen for, or 0:
// also while a request waits for the window system. Call it on the UI
// goroutine.
func (w *Window) FullscreenElement() changeset.NodeID {
	if !w.fsEntered {
		return 0
	}
	return w.fsNode
}

func (w *Window) awaitFullscreen(n changeset.NodeID, tries int) {
	w.app.sched.Schedule(50*time.Millisecond, func() {
		switch {
		case w.closed || w.fsNode != n || w.fsEntered:
		case w.plat.Fullscreen():
			w.checkFullscreen()
		case tries == 0:
			w.fsNode = 0
			w.fireFullscreen(n, "fullscreenerror")
		default:
			w.awaitFullscreen(n, tries-1)
		}
	})
}

// checkFullscreen reports a change the window system made: entering as asked,
// or leaving by its own controls.
func (w *Window) checkFullscreen() {
	if w.fsNode == 0 {
		return
	}
	switch on := w.plat.Fullscreen(); {
	case on && !w.fsEntered:
		w.fsEntered = true
		n := w.fsNode
		w.app.sched.Schedule(0, func() { w.fireFullscreen(n, "fullscreenchange") })
	case !on && w.fsEntered:
		n := w.fsNode
		w.fsNode, w.fsEntered = 0, false
		w.app.sched.Schedule(0, func() { w.fireFullscreen(n, "fullscreenchange") })
	}
}

func (w *Window) fireFullscreen(n changeset.NodeID, typ string) {
	if w.mh != nil {
		w.mh.fullscreenChanged(w.FullscreenElement())
	}
	id := w.doc.PageID(n)
	if w.closed || id == onerender.NoNode {
		return
	}
	p := w.doc.Page()
	if err := w.doc.Guard(func() {
		p.DispatchEvent(id, &onerender.Event{Type: typ, Bubbles: true, Composed: true, Trusted: true})
	}); err != nil {
		w.errs = append(w.errs, err)
	}
	w.doc.MarkDirty()
}

// expanded is the expanded state of an accessible element. A button that
// shows or hides a popover (popovertarget, or a popover command) says whether
// it is showing (HTML AAM, popover invokers); otherwise the element's own
// state stands.
func (w *Window) expanded(n *dom.Node, own dom.Tri) dom.Tri {
	// A summary says whether its details element is open, which the person
	// changes in the page.
	if p := n.Parent(); n.Tag() == "summary" && p != nil && p.Tag() == "details" {
		if _, open := w.doc.Page().Tree().Attr(w.doc.PageID(p.ID()), "open"); open {
			return dom.True
		}
		return dom.False
	}
	if own != dom.Unset || n.Tag() != "button" {
		return own
	}
	a := n.Attributes()
	target, ok := a["popovertarget"]
	if !ok {
		switch strings.ToLower(a["command"]) {
		case "toggle-popover", "show-popover", "hide-popover":
			target, ok = a["commandfor"]
		}
	}
	if !ok {
		return own
	}
	doc := w.doc.Ref()
	for _, t := range popovers(doc) {
		if t.Attributes()["id"] == target {
			if w.doc.Page().InTopLayer(w.doc.PageID(t.ID())) {
				return dom.True
			}
			break
		}
	}
	return dom.False
}

func popovers(d *dom.Document) []*dom.Node {
	ns, err := d.QueryAll("[popover]")
	if err != nil {
		return nil
	}
	return ns
}
