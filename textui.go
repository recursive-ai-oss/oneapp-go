package oneapp

import (
	"runtime"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/undokeys"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// textState is what a window keeps for text work beyond the page itself: the
// edit menu and its handles, the find bar, spelling marks and autofill.
type textState struct {
	// context holds the last contextmenu event and keydown the page saw, so
	// the window's own answer can be skipped when a listener cancels it.
	context, keydown *onerender.Event

	menu *editMenu
	// menusOpened counts the system menus whose closing is still to come.
	menusOpened int
	touch       touchEdit
	find        *findBar
	// what the focused field could undo before the last key reached it
	fieldUndo, fieldRedo bool
	handles              bool
	swallow              bool // the lift of a touch a long press consumed
	barHeld              bool // the button went down on a scroll bar
	drag                 *thumbDrag
	// submitted is the form last submitted, not described again until focus leaves it.
	submitted    onerender.NodeID
	submittedSet bool
}

// initText attaches the text features to a new page.
func (w *Window) initText() {
	p := w.doc.Page()
	root := w.doc.PageID(changeset.Root)
	p.AddEventListener(root, "contextmenu", func(e *onerender.Event) { w.text.context = e }, onerender.ListenerOptions{})
	p.AddEventListener(root, "keydown", func(e *onerender.Event) { w.text.keydown = e }, onerender.ListenerOptions{})
	p.AddEventListener(root, "submit", func(e *onerender.Event) { w.text.submitted, w.text.submittedSet = e.Target, true }, onerender.ListenerOptions{Capture: true})
	w.doc.Decorate = w.decorate
	w.initSpelling()
}

// images is where the painters find the pixels of image items: the page's own,
// and the find bar's.
func (w *Window) images() pixelSource { return overlaySource{w} }

type pixelSource interface {
	ImagePixels(h onerender.ImageHandle) (int, int, []byte, bool)
	ImageSVG(h onerender.ImageHandle) ([]byte, bool)
}

type overlaySource struct{ w *Window }

func (s overlaySource) ImagePixels(h onerender.ImageHandle) (int, int, []byte, bool) {
	if f := s.w.text.find; f != nil && h >= findImageBase {
		if h != findImageBase+f.version || f.img == nil {
			return 0, 0, nil, false
		}
		return f.img.Rect.Dx(), f.img.Rect.Dy(), f.img.Pix, true
	}
	if v, ok := s.w.doc.Page().HostImage(h); ok && v&viewedImage != 0 {
		return s.w.viewedPixels(v)
	}
	return s.w.doc.Page().ImagePixels(h)
}

func (s overlaySource) ImageSVG(h onerender.ImageHandle) ([]byte, bool) {
	return s.w.doc.Page().ImageSVG(h)
}

// decorate draws what lies over the page: the selection handles and the find bar.
func (w *Window) decorate(l *onerender.DisplayList) {
	if w.text.handles {
		w.paintHandles(l)
	}
	if w.text.find != nil {
		w.paintFindBar(l)
	}
}

// textInput gives the window's text features the first look at an event. It
// reports whether the event was consumed.
func (w *Window) textInput(ev event.Event) bool {
	// A system menu takes the keyboard itself; a key that reaches the window
	// while one is open, an injected one, still closes it with Escape.
	if m := w.text.menu; m != nil && m.popup == nil {
		if e, ok := ev.(event.Key); ok && e.Down && e.Key == keys.KeyEscape {
			w.closeMenu()
			return true
		}
	}
	if m := w.text.menu; m != nil && m.popup != nil && !m.popup.Closed() {
		switch e := ev.(type) {
		case event.Key, event.Text, event.Composition:
			// The open menu holds the keyboard, as a popup grab does.
			m.popup.handle(ev)
			return true
		case event.PointerButton:
			if e.Down {
				m.popup.destroy()
			}
		}
	}
	if w.scrollBarInput(ev) {
		return true
	}
	switch e := ev.(type) {
	case event.PointerButton:
		touch := e.Pointer != event.PointerMouse
		x, y := float64(e.X), float64(e.Y)
		if f := w.text.find; f != nil {
			if f.contains(w, x, y) {
				w.findPointer(f, e)
				return true
			}
			if e.Down {
				f.focused = false
				w.findDirty()
			}
		}
		if touch {
			return w.touchButton(x, y, e.Down)
		}
		if e.Down {
			w.hideHandles()
		}
	case event.PointerMove:
		if e.Pointer != event.PointerMouse {
			return w.touchMove(float64(e.X), float64(e.Y))
		}
	case event.Key:
		if f := w.text.find; f != nil && f.focused {
			return w.findKey(f, e)
		}
		if e.Down {
			w.hideHandles()
		}
	case event.Text:
		if f := w.text.find; f != nil && f.focused {
			if !controlOnly(e.Text) {
				f.doc.Text(e.Text)
				w.findSync(f)
			}
			return true
		}
	case event.Composition:
		if f := w.text.find; f != nil && f.focused {
			f.doc.Composition(e.Text, e.CursorStart)
			w.findSync(f)
			return true
		}
	}
	return false
}

// textAfter runs what an event asks for once the page has had it and did not
// cancel it: the edit menu and the find bar's keys.
func (w *Window) textAfter(ev event.Event) {
	switch e := ev.(type) {
	case event.PointerButton:
		c := w.text.context
		w.text.context = nil
		if c != nil && !c.DefaultPrevented && e.Down && e.Pointer == event.PointerMouse && e.Button == event.ButtonRight {
			w.contextMenu(float64(e.X), float64(e.Y))
		}
	case event.Key:
		k := w.text.keydown
		w.text.keydown = nil
		if !e.Down || k != nil && k.DefaultPrevented {
			return
		}
		key, _ := native.KeyValue(e.Key, e.Modifiers)
		m := native.ModifiersOf(e.Modifiers)
		command := m&(onerender.ModControl|onerender.ModMeta) != 0 && m&onerender.ModAlt == 0
		switch s := undokeys.Match(key, m&onerender.ModControl != 0, m&onerender.ModMeta != 0, m&onerender.ModShift != 0, m&onerender.ModAlt != 0, runtime.GOOS == "darwin"); {
		case s == undokeys.UndoChord && !w.text.fieldUndo:
			_, err := w.runHistory(false)
			w.undoFailed(err)
		case s == undokeys.RedoChord && !w.text.fieldRedo:
			_, err := w.runHistory(true)
			w.undoFailed(err)
		case command && strings.EqualFold(key, "f") && w.FindShortcut():
			w.openFind()
		case w.text.find != nil && (key == "F3" || command && strings.EqualFold(key, "g")):
			w.findStep(w.text.find, m&onerender.ModShift == 0)
		case w.text.find != nil && key == "Escape":
			w.closeFind()
		case key == "ContextMenu" || key == "F10" && m == onerender.ModShift:
			w.keyboardMenu()
		}
	}
}

// domNode returns the reference node of a page node, or nil.
func (w *Window) domNode(id onerender.NodeID) *dom.Node {
	n := w.doc.NodeOf(id)
	if n == 0 {
		return nil
	}
	return w.doc.Ref().Node(n)
}

// textTarget is what an edit command applies to.
type textTarget struct {
	kind string // "field", "editable", "text" or "none"
	node *dom.Node
	id   onerender.NodeID
}

func isField(n *dom.Node) bool {
	return n != nil && n.IsElement() && isTextControl(n.Tag(), n.Attributes()["type"])
}

func isEditable(n *dom.Node) bool {
	if n == nil || !n.IsElement() {
		return false
	}
	v, ok := n.Attributes()["contenteditable"]
	return ok && !strings.EqualFold(v, "false")
}

// targetOf finds the field or editing host that holds a node.
func (w *Window) targetOf(id onerender.NodeID) textTarget {
	for n := w.domNode(id); n != nil; n = n.Parent() {
		if isField(n) {
			return textTarget{"field", n, w.doc.PageID(n.ID())}
		}
		if isEditable(n) {
			return textTarget{"editable", n, w.doc.PageID(n.ID())}
		}
	}
	return textTarget{kind: "none"}
}

func (w *Window) focusedTarget() textTarget {
	if a := w.doc.ActiveElement(); a != 0 {
		return w.targetOf(w.doc.PageID(a))
	}
	return textTarget{kind: "none"}
}

func attrOf(n *dom.Node, name string) (string, bool) {
	if n == nil {
		return "", false
	}
	v, ok := n.Attributes()[name]
	return v, ok
}

func (t textTarget) readOnly() bool {
	_, ro := attrOf(t.node, "readonly")
	_, dis := attrOf(t.node, "disabled")
	return ro || dis
}

func (t textTarget) password() bool {
	v, _ := attrOf(t.node, "type")
	return strings.EqualFold(v, "password")
}

// selectedText is what Copy would put on the clipboard.
func (w *Window) selectedText(t textTarget) string {
	if t.kind == "field" {
		if st, ok := w.doc.Page().State(t.id); ok && !t.password() {
			return utf16Slice(st.Value, st.SelectionStart, st.SelectionEnd)
		}
		return ""
	}
	return w.doc.Page().SelectedText()
}

func utf16Slice(s string, from, to int) string {
	u := utf16.Encode([]rune(s))
	from, to = max(0, min(from, len(u))), max(0, min(to, len(u)))
	if from >= to {
		return ""
	}
	return string(utf16.Decode(u[from:to]))
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// pageText is the text content of a node of the page's own tree.
func pageText(t *onerender.Tree, id onerender.NodeID) string {
	if t.Kind(id) == onerender.NodeText {
		return t.Text(id)
	}
	var b strings.Builder
	for c := range t.Children(id) {
		b.WriteString(pageText(t, c))
	}
	return b.String()
}

// overSelectableText reports whether a point is on text the person can select.
func (w *Window) overSelectableText(x, y float64) bool {
	p := w.doc.Page()
	c, ok := p.CaretFromPoint(x, y)
	if !ok || !c.InText || p.UsedUserSelect(c.Element) == onerender.UserSelectNone {
		return false
	}
	for _, r := range p.TextRects(c.Text) {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return true
		}
	}
	return false
}

// bullets stands in for a password, one for each character.
func bullets(s string) string { return strings.Repeat("•", utf8.RuneCountInString(s)) }

// isDateField reports a date or time input, which takes typed digits.
func isDateField(tag, typ string) bool {
	if tag != "input" {
		return false
	}
	switch strings.ToLower(typ) {
	case "date", "time", "month", "week", "datetime-local":
		return true
	}
	return false
}

// dateFocused reports whether a date or time input has the focus.
func (w *Window) dateFocused() bool {
	if id := w.doc.ActiveElement(); id != 0 {
		if n := w.doc.Ref().Node(id); n != nil {
			typ, _ := attrOf(n, "type")
			return isDateField(n.Tag(), typ)
		}
	}
	return false
}

// repaint marks the window to draw again.
func (w *Window) repaint() {
	w.doc.MarkDirty()
	w.invalid = true
}
