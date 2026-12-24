package oneapp

// Drag and drop between a page and other programs (HTML, "Drag and drop"):
// what the system drags over a window reaches the page's drag events, and a
// drag the page started that leaves the window becomes the system's. The page
// keeps such a drag open until the system says what came of it, since a move
// of editable text deletes it.

import (
	"image"
	"image/draw"
	"math"
	"net/url"
	"slices"
	"strings"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
)

type dragState struct {
	// Listeners of OnFilesDropped; a removed one is nil.
	off bool // SetAcceptDrops(false)

	// A drag over the window: what the page was given, and its files.
	over     *onerender.DataTransfer
	paths    []string
	accepted event.DragAction // what the system was last told

	// The page's own drag, from dragstart; handed says the system has it.
	src          onerender.NodeID
	data         *onerender.DataTransfer
	handed       bool
	selected     bool    // it is selected text, not an element
	touched      bool    // a finger held it when the system took it
	took         string  // the effect of a drop on a window of this app, "" for none yet
	grabX, grabY float64 // where it was taken hold of, CSS px
}

// CanAcceptDrops reports whether this window system delivers what other
// programs drag onto a window. It does not change with [Window.SetAcceptDrops].
// UI goroutine only.
func (w *Window) CanAcceptDrops() bool { return w.plat.CanAcceptDrops() }

// AcceptsDrops reports whether drags from other programs reach the window.
// UI goroutine only.
func (w *Window) AcceptsDrops() bool { return w.plat.AcceptsDrops() }

// SetAcceptDrops turns drops from other programs on or off. They are on where
// the system can deliver them: the page's drag events and [Window.OnFilesDropped]
// decide what is taken, and anything else is refused. Off, the system does not
// offer drags to the window at all. Turning them on where they cannot work is
// [oneplatform.ErrUnsupported]. UI goroutine only.
func (w *Window) SetAcceptDrops(on bool) error {
	if err := w.plat.SetAcceptDrops(on); err != nil {
		return err
	}
	w.drag.off = !on
	if !on {
		w.leaveDrag()
	}
	return nil
}

// OnFilesDropped adds a listener for files and folders dropped on the window
// that the page did not take, with their absolute paths. While there is one, a
// drag of files is accepted anywhere over the window. The returned function
// removes it. UI goroutine only.
func (w *Window) OnFilesDropped(fn func(paths []string)) (remove func()) {
	return w.onFiles.Add(fn)
}

func (w *Window) listensForFiles() bool {
	return w.onFiles.Len() > 0
}

// watchDrags readies a new page for drags.
func (w *Window) watchDrags() {
	w.drag = dragState{off: w.drag.off}
	// A window system without drops says so through CanAcceptDrops.
	_ = w.plat.SetAcceptDrops(!w.drag.off && w.plat.CanAcceptDrops())
	// Capture on the window runs before the page's own listeners, which may
	// then add to or replace what is put there (HTML, the drag data store of a
	// dragged link or image).
	w.doc.Page().AddEventListener(onerender.NodeWindow, "dragstart", func(e *onerender.Event) {
		if e.DataTransfer == nil {
			return
		}
		w.drag.src, w.drag.data, w.drag.handed, w.drag.took = e.Target, e.DataTransfer, false, ""
		w.drag.grabX, w.drag.grabY = e.ClientX, e.ClientY
		// Selected text arrives with its data, an element with none.
		w.drag.selected = len(e.DataTransfer.Types()) > 0
		if u := w.draggedURL(e.Target); u != "" && !w.drag.selected {
			e.DataTransfer.SetData(mimeURIList, u)
			e.DataTransfer.SetData("text/plain", u)
		}
	}, onerender.ListenerOptions{Capture: true})
}

// draggedURL is the address of a dragged link or image.
func (w *Window) draggedURL(id onerender.NodeID) string {
	tree := w.doc.Page().Tree()
	attr := map[string]string{"a": "href", "img": "src"}[tree.Tag(id)]
	if attr == "" {
		return ""
	}
	v, ok := tree.Attr(id, attr)
	if !ok {
		return ""
	}
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil {
		return ""
	}
	if base, err := url.Parse(w.spec.BaseURL); err == nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme == "" {
		return ""
	}
	return u.String()
}

// dragEvent handles the platform's drag events.
func (w *Window) dragEvent(ev event.Event) bool {
	switch e := ev.(type) {
	case event.DragEnter:
		w.dragOver(e.Offer, e.X, e.Y, true)
	case event.DragOver:
		w.dragOver(e.Offer, e.X, e.Y, false)
	case event.DragLeave:
		w.leaveDrag()
	case event.Drop:
		w.drop(e.Offer, e.X, e.Y)
	case event.DragDone:
		w.dragDone(e.Action)
	default:
		return false
	}
	w.doc.MarkDirty()
	return true
}

func (w *Window) dragPoint(x, y float32) onerender.PointerInput {
	z := w.pageScale()
	return onerender.PointerInput{X: cssPx(float64(x) / z), Y: cssPx(float64(y) / z)}
}

// dragSource is the window of the app whose drag the system has, or nil.
func (a *App) dragSource() *Window {
	for _, w := range a.windows {
		if w.drag.handed && !w.closed {
			return w
		}
	}
	return nil
}

// transfer is what an offer holds, as the page sees it, and the paths of its
// files. Files are read only when dropped; before that one nameless entry
// stands for them, so that Types says "Files".
func (w *Window) transfer(o event.DragOffer, dropped bool) (*onerender.DataTransfer, []string) {
	// The app's own drag is not read back from the system, which would wait on
	// this goroutine to send it.
	if src := w.app.dragSource(); src != nil {
		d := *src.drag.data
		return &d, uriListFiles([]byte(d.Data(mimeURIList)))
	}
	d := w.doc.Page().NewDataTransfer()
	var paths, links []string
	if o.HasFiles() {
		// A list that cannot be read yet is read again at the drop.
		paths, _ = o.Files()
		links, _ = o.URLs()
	}
	if len(paths) > maxTransferFiles {
		paths = paths[:maxTransferFiles]
	}
	// A drag of files carries no text, though file managers offer their names.
	if len(paths) == 0 && o.HasText() {
		s, _ := o.Text()
		d.SetData("text/plain", s)
	}
	if o.HasHTML() {
		s, _ := o.HTML()
		d.SetData(mimeHTML, s)
	}
	if len(links) > 0 {
		d.SetData(mimeURIList, strings.Join(links, "\r\n"))
	}
	switch {
	case dropped:
		for _, f := range chosenFiles(paths) {
			_ = d.AddFile(f) // past the page's limit the rest are left out
		}
	case len(paths) > 0:
		_ = d.AddFile(onerender.File{})
	}
	var allowed []string
	for _, a := range []event.DragAction{event.DragCopy, event.DragMove, event.DragLink} {
		if o.Allowed()&a != 0 {
			allowed = append(allowed, a.String())
		}
	}
	d.SetEffectAllowed(effectAllowed(allowed))
	return d, paths
}

func dragAction(effect string) event.DragAction {
	switch effect {
	case "copy":
		return event.DragCopy
	case "move":
		return event.DragMove
	case "link":
		return event.DragLink
	}
	return event.DragNone
}

// fileAction is what taking files for the OnFilesDropped listeners does. It
// is never a move: the listeners are only told the paths, and a source told of
// a move may delete the files.
func (w *Window) fileAction(o event.DragOffer) event.DragAction {
	if len(w.drag.paths) == 0 || !w.listensForFiles() {
		return event.DragNone
	}
	if o.Allowed()&event.DragCopy != 0 {
		return event.DragCopy
	}
	return o.Allowed() & event.DragLink
}

func (w *Window) dragOver(o event.DragOffer, x, y float32, enter bool) {
	in, p := w.dragPoint(x, y), w.doc.Page()
	effect := "none"
	switch {
	case w.drag.handed:
		// The page's own drag came back: it is still open in the page, which
		// moves its own text itself.
		w.drag.over, w.drag.paths = w.drag.data, uriListFiles([]byte(w.drag.data.Data(mimeURIList)))
		_ = w.doc.Guard(func() { effect = p.MoveExternalDrag(in) })
	case enter || w.drag.over == nil:
		w.drag.over, w.drag.paths = w.transfer(o, false)
		_ = w.doc.Guard(func() {
			p.BeginExternalDrag(w.drag.over, in)
			// HTML fires dragover after dragenter before anything is decided.
			effect = p.MoveExternalDrag(in)
		})
	default:
		_ = w.doc.Guard(func() { effect = p.MoveExternalDrag(in) })
	}
	a := dragAction(effect)
	if a == event.DragNone {
		a = w.fileAction(o)
	}
	o.Accept(a)
	w.drag.accepted = o.Accepted()
}

func (w *Window) leaveDrag() {
	if w.drag.over == nil {
		return
	}
	p := w.doc.Page()
	_ = w.doc.Guard(func() {
		p.MoveExternalDrag(onerender.PointerInput{Action: onerender.PointerLeave})
		if !w.drag.handed {
			p.CancelDrag()
		}
	})
	w.drag.over, w.drag.paths = nil, nil
}

func (w *Window) drop(o event.DragOffer, x, y float32) {
	if w.drag.over == nil {
		w.dragOver(o, x, y, true)
	}
	in, p := w.dragPoint(x, y), w.doc.Page()
	paths := w.drag.paths
	if !w.drag.handed {
		// The page keeps the DataTransfer the drag began with, so fill that
		// one with what can be read now.
		var full *onerender.DataTransfer
		full, paths = w.transfer(o, true)
		*w.drag.over = *full
		w.drag.paths = paths
	}
	effect := "none"
	w.doc.SetDroppedPaths(paths)
	_ = w.doc.Guard(func() { effect, _ = p.DropExternalDrag(in) })
	w.doc.SetDroppedPaths(nil)
	a := dragAction(effect)
	if a == event.DragNone {
		if a = w.fileAction(o); a != event.DragNone {
			for fn := range w.onFiles.All() {
				w.app.guard(FaultEventHandler, func() { fn(slices.Clone(paths)) })
			}
		}
	}
	// Windows and macOS answer the system before the page has had the drop,
	// so a drag within the app is told here what really came of it.
	if src := w.app.dragSource(); src != nil {
		src.drag.took = a.String()
	}
	o.Finish(a)
	w.drag.over, w.drag.paths = nil, nil
}

// dragPastEdge hands the page's drag to the system once the pointer, at x, y
// in CSS px, has left the window.
func (w *Window) dragPastEdge(x, y float64, touched bool) {
	p := w.doc.Page()
	if w.drag.data == nil || w.drag.handed || w.drag.over != nil || !p.IsExternalDrag() || !w.plat.CanStartDrag() {
		return
	}
	if vw, vh, _ := w.pageView(); x >= 0 && y >= 0 && x < vw && y < vh {
		return
	}
	data, allowed := dragOut(w.drag.data)
	data.Image, data.HotSpot = w.dragPicture()
	if err := w.plat.StartDrag(data, allowed); err != nil {
		return // nothing to give, or a drag already runs: it stays in the page
	}
	w.drag.handed, w.drag.touched = true, touched
	_ = w.doc.Guard(func() { p.MoveExternalDrag(onerender.PointerInput{Action: onerender.PointerLeave, X: x, Y: y}) })
}

// duringSystemDrag keeps from the page the input of a window whose drag the
// system has: a release delivered to it would drop where the pointer was last
// seen. It reports whether the event is used up.
func (w *Window) duringSystemDrag(ev event.Event) bool {
	if !w.drag.handed {
		return false
	}
	switch e := ev.(type) {
	case event.PointerMove, event.PointerButton, event.PointerInside, event.Touch:
		return true
	case event.Key:
		if e.Key == keys.KeyEscape {
			if e.Down {
				w.plat.CancelDrag()
			}
			return true
		}
	}
	return false
}

// dragPicture is the dragged element or selected text as the window shows it,
// and the point of it that was taken hold of (HTML, the default drag image).
// Text selected in a text field has none.
func (w *Window) dragPicture() (image.Image, image.Point) {
	r, ok := w.doc.Page().BoundingClientRect(w.drag.src)
	if w.drag.selected {
		r, ok = union(w.doc.Page().SelectionRects())
	}
	shown := w.pres.Image()
	if !ok || shown == nil {
		return nil, image.Point{}
	}
	_, _, dpr := w.pageView()
	at := image.Rect(int(r.X*dpr), int(r.Y*dpr), int(math.Ceil((r.X+r.W)*dpr)), int(math.Ceil((r.Y+r.H)*dpr))).Intersect(shown.Rect)
	if at.Empty() {
		return nil, image.Point{}
	}
	// A copy: the presenter draws over its image.
	out := image.NewNRGBA(image.Rectangle{Max: at.Size()})
	draw.Draw(out, out.Rect, shown, at.Min, draw.Src)
	return out, image.Pt(int(w.drag.grabX*dpr), int(w.drag.grabY*dpr)).Sub(at.Min)
}

func union(rs []onerender.Rect) (onerender.Rect, bool) {
	if len(rs) == 0 {
		return onerender.Rect{}, false
	}
	u := rs[0]
	for _, r := range rs[1:] {
		x, y := min(u.X, r.X), min(u.Y, r.Y)
		u = onerender.Rect{X: x, Y: y, W: max(u.X+u.W, r.X+r.W) - x, H: max(u.Y+u.H, r.Y+r.H) - y}
	}
	return u, true
}

// dragOut is what the system is given of a page's drag.
func dragOut(t *onerender.DataTransfer) (oneplatform.DragData, event.DragAction) {
	d := oneplatform.DragData{Text: t.Data("text/plain"), HTML: t.Data(mimeHTML)}
	for _, line := range strings.Split(t.Data(mimeURIList), "\n") {
		line = strings.TrimSpace(line)
		u, err := url.Parse(line)
		switch {
		case line == "" || line[0] == '#' || err != nil || u.Scheme == "":
		case u.Scheme == "file":
			if p, ok := localPath(line); ok {
				d.Files = append(d.Files, p)
			}
		default:
			d.URLs = append(d.URLs, line)
		}
	}
	for _, f := range t.Types() {
		if f == mimeHTML || f == mimeURIList || strings.HasPrefix(f, "text/plain") || !strings.Contains(f, "/") {
			continue
		}
		if d.Custom == nil {
			d.Custom = map[string][]byte{}
		}
		d.Custom[f] = []byte(t.Data(f))
	}
	var allowed event.DragAction
	switch t.EffectAllowed() {
	case "none":
	case "copy":
		allowed = event.DragCopy
	case "move":
		allowed = event.DragMove
	case "link":
		allowed = event.DragLink
	case "copyMove":
		allowed = event.DragCopy | event.DragMove
	case "copyLink":
		allowed = event.DragCopy | event.DragLink
	case "linkMove":
		allowed = event.DragLink | event.DragMove
	default:
		allowed = event.DragCopy | event.DragMove | event.DragLink
	}
	return d, allowed
}

// dragDone ends a drag the system had: the page gets dragend with what the
// target did, and a move deletes editable text that was dragged.
func (w *Window) dragDone(a event.DragAction) {
	if !w.drag.handed {
		return
	}
	// A window of this app that took the drop knows better than the system what
	// it did with it.
	if w.drag.took != "" && a != event.DragNone {
		a = dragAction(w.drag.took)
	}
	touched := w.drag.touched
	w.drag.data, w.drag.handed, w.drag.took = nil, false, ""
	_ = w.doc.Guard(func() { w.doc.Page().FinishDrag(a.String()) })
	if touched {
		w.touch(event.TouchCancel, w.finger.ID, float64(w.finger.X), float64(w.finger.Y), 0)
	}
}
