package kit

import (
	"strings"
	"time"

	"recursiveai.org/go/oneapp/internal/hostclip"
	"recursiveai.org/go/oneapp/kit/markdown"
	"recursiveai.org/go/oneui"
)

//go:generate go run recursiveai.org/go/oneui/cmd/oneui generate

// Clipboard is the text clipboard a text component copies to and pastes from.
type Clipboard interface {
	// ReadText calls fn with the clipboard's text, now or later: a browser
	// reads its clipboard asynchronously. fn runs on the component's thread.
	ReadText(fn func(text string))
	// WriteText replaces the clipboard's text.
	WriteText(text string)
}

// SystemClipboard is the clipboard of the host the app runs on: the desktop's
// clipboard in a native window and the page's in a browser. When the host has
// none (a headless run), it is a private in-process clipboard, so copy and
// paste still work inside the app.
var SystemClipboard Clipboard = systemClipboard{}

// ClipboardSource names the clipboard a component uses, as in
// &ClipboardSource{clipboard}. It is a struct because the parameters of a
// component cannot be of an interface type.
type ClipboardSource struct{ Clipboard }

type systemClipboard struct{}

var privateClip string

func (systemClipboard) ReadText(fn func(string)) {
	if !hostclip.Read(fn) {
		fn(privateClip)
	}
}

func (systemClipboard) WriteText(s string) {
	if !hostclip.Write(s) {
		privateClip = s
	}
}

// The default height of an autosizing editor is one line plus its padding; the
// style sheet sets it and these are what hit-testing needs to know about it.
const (
	// mdFlatPad is the horizontal padding of fenced-code and table rows, in px.
	mdFlatPad = 12.0
	// mdDefaultCell is the width of a character cell in px when the probe
	// cannot be measured.
	mdDefaultCell = 7.8
	// mdChangeDelay is the default debounce of OnChange.
	mdChangeDelay = 500 * time.Millisecond
	// mdMultiClick is the longest gap between presses that count as a
	// double or triple click.
	mdMultiClick = 450 * time.Millisecond
)

// mdHeadingScale is the font size of heading levels 1 to 6 relative to the
// body, which hit-testing needs for the width of a character cell.
var mdHeadingScale = [7]float64{1, 1.55, 1.3, 1.15, 1.05, 1, 0.95}

// mdSeg is a run of text in a row, or the caret.
type mdSeg struct {
	Key   int
	Class string
	Text  string
	Caret bool
}

// mdRow is one visible source line as the template sees it.
type mdRow struct {
	Key         int
	Class       string
	Segs        []mdSeg
	Toggle      bool
	Collapsed   bool
	ToggleLabel string
	Chevron     string
	Copy        bool
	CopyLabel   string
	Preview     bool
}

// mdRowCache remembers a row's segments so a keystroke rebuilds only the
// lines it touched.
type mdRowCache struct {
	text  string
	spans []markdown.Span // relative to the line
	plain bool            // built with no selection and no caret in the line
	segs  []mdSeg
}

// mdCell and mdTableRow are the table preview as the template sees it.
type mdCell struct {
	Key   int
	Align string
	Runs  []mdRun
}

type mdRun struct {
	Key   int
	Class string
	Text  string
}

type mdTableRow struct {
	Key   int
	Cells []mdCell
}

// MarkdownEditor edits markdown source with its syntax styled in place: there
// is no preview pane, the text you type is the text you see, with headings,
// emphasis, code, links, lists and quotes highlighted as you go. It has no
// toolbar and does no file I/O; a host wraps it for that.
//
// It has three uses, chosen by its parameters:
//
//   - a full editor (the default), which fills its parent and scrolls inside;
//   - a read-only view (ReadOnly), for showing a message body: the markdown is
//     rendered as a document (headings, emphasis, bulleted and numbered lists,
//     links, quotes, code blocks with a Copy button, tables) with its syntax
//     characters gone. Pressing selects a block and dragging selects a range of
//     blocks; Ctrl+A selects all and Ctrl+C copies the markdown of the
//     selected blocks. Source shows the styled markdown source there instead;
//   - an autosizing composer (Mode "autosize"), which grows with its text
//     between --markdown-editor-min-height and --markdown-editor-max-height
//     and submits on Ctrl+Enter or Cmd+Enter (SubmitOnModEnter) or on Enter
//     (SubmitOnEnter).
//
// Editing: undo and redo (Ctrl+Z, Ctrl+Shift+Z, Ctrl+Y); Enter continues a
// bullet list and, on an empty bullet, ends it; Backspace right after a
// bullet marker takes the marker off; Tab and Shift+Tab indent and outdent the
// line by two spaces; Shift+Enter inserts a plain newline; Alt+Up and Alt+Down
// move the selected lines; typing ">>" adds the closing "<<" of an inline
// comment, which Escape takes out again. Headings fold from the chevron that
// appears when the pointer is over them. A fenced code block has a Copy
// button, and a pipe table a Preview button that opens it as an HTML table.
//
// Offsets in the API are byte offsets into the text, on character boundaries.
// The text is stored with "\n" line breaks. While a text input method is
// composing, the pre-edit text is held by the input method and shown when it
// commits.
//
// A MarkdownEditor and its Context run on one thread. Value is the text: set
// it to load a document (this resets the undo history and does not call
// OnInput); read it with Text or from OnInput and OnChange.
type MarkdownEditor struct {
	oneui.Base
	// Value is the markdown text the host wants shown. A Value that differs
	// from the one set before, and from the text in the editor, replaces the
	// text and clears the undo history: that is how a host loads another
	// document, or empties a composer after a submit. Edits made in the
	// editor do not change Value, so a host that never mirrors them back
	// keeps its original text there without undoing the user's edits, and a
	// host that mirrors OnInput into Value changes nothing. Text is the
	// current text.
	Value string `oneui:"param"`
	// Placeholder is shown while the text is empty.
	Placeholder string `oneui:"param"`
	// ReadOnly shows the text without letting it be edited, rendered as a
	// formatted document unless Source is set; see the type's description.
	ReadOnly bool `oneui:"param"`
	// Source makes a ReadOnly editor show the markdown source with its syntax
	// styled, as the editable one does, instead of the formatted document.
	Source bool `oneui:"param"`
	// Mode is "filling" (or empty): the editor fills its parent and scrolls
	// inside; or "autosize": it is as tall as its text, up to
	// --markdown-editor-max-height.
	Mode EditorMode `oneui:"param"`
	// SubmitOnEnter makes a plain Enter call OnSubmit instead of inserting a
	// newline; Shift+Enter still inserts one.
	SubmitOnEnter bool `oneui:"param"`
	// SubmitOnModEnter makes Ctrl+Enter or Cmd+Enter call OnSubmit.
	SubmitOnModEnter bool `oneui:"param"`
	// DebounceMs is how many milliseconds after the last edit OnChange is
	// called. Zero means 500; a negative value means at once.
	DebounceMs int `oneui:"param"`
	// Label is the accessible name of the editor.
	Label string `oneui:"param"`
	// Clipboard holds the clipboard that copy, cut, paste and the Copy button
	// of code blocks use; nil uses [SystemClipboard].
	Clipboard *ClipboardSource `oneui:"param"`
	// OnInput is called with the text after every edit made in the editor
	// (typing, paste, undo and redo, InsertAtCursor), not when Value is set.
	OnInput func(string) `oneui:"param"`
	// OnChange is called with the text once edits have stopped for Debounce.
	OnChange func(string) `oneui:"param"`
	// OnSubmit is called with the text when a submit key is pressed.
	OnSubmit func(string) `oneui:"param"`
	// OnUndoState is called when whether undo or redo is available changes.
	OnUndoState func(canUndo, canRedo bool) `oneui:"param"`
	// OnLink is called with the destination of a link the user clicks in a
	// rendered read-only editor. Without it links are shown but do nothing: the
	// kit does not open addresses itself, the host decides how.
	OnLink func(url string) `oneui:"param"`
	// OnFocus is called when the editor gains focus.
	OnFocus func() `oneui:"param"`
	// OnBlur is called when the editor loses focus.
	OnBlur func() `oneui:"param"`

	// rev changes whenever the editor's own state does; it is what the
	// template's bindings watch.
	rev int

	// Set by the template, which binds the elements; do not set them.
	Scroll, Content, Probe, Sink, Caret, Panel oneui.ElementRef

	ed        *markdown.Editor
	applied   string // the Value last loaded into the editor
	lines     []markdown.Line
	ids       []int
	nextID    int
	collapsed map[int]bool
	keyLine   map[int]int // row key -> line index, for the rows on show
	cache     map[int]*mdRowCache
	rows      []mdRow
	stale     bool
	focused   bool
	copied    map[int]bool
	modal     *markdown.Table
	reveal    bool
	changeT   *oneui.Timer
	copiedT   *oneui.Timer
	lastUndo  [2]bool

	// The rendered view: the blocks of the text, the selected range of them
	// (-1 for none) and the flags that say which view was built last.
	blocks     []markdown.Block
	blocksText string
	blocksOK   bool
	blks       []mdBlk
	rsel       [2]int
	rowsOld    bool
	blksOld    bool
	pressAt    time.Time
	pressN     int
	pressOff   int
	// clock returns the time that decides whether clicks are multi-clicks and
	// whether typing continues an undo step; nil means time.Now. Tests set it.
	clock func() time.Time
}

func (c *MarkdownEditor) now() time.Time {
	if c.clock != nil {
		return c.clock()
	}
	return time.Now()
}

func (c *MarkdownEditor) clip() Clipboard {
	if s := c.Clipboard; s != nil && s.Clipboard != nil {
		return s.Clipboard
	}
	return SystemClipboard
}

// ensure creates the editor on first use and loads a Value the host changed.
func (c *MarkdownEditor) ensure() {
	if c.ed == nil {
		c.ed = markdown.NewEditor(c.Value)
		c.ed.Now = c.clock
		c.applied = c.Value
		c.collapsed = map[int]bool{}
		c.cache = map[int]*mdRowCache{}
		c.copied = map[int]bool{}
		c.rsel = [2]int{-1, -1}
		c.rowsOld, c.blksOld = true, true
		c.afterEdit("")
	} else if c.Value != c.applied {
		// The host set a new Value. When it is the text the editor already
		// holds (a host that mirrors OnInput back) there is nothing to load.
		c.applied = c.Value
		if markdown.Normalize(c.Value) != c.ed.Text() {
			c.load(c.Value)
		}
	}
	if c.rendered() {
		if c.stale || c.blksOld || c.blocksText != c.ed.Text() {
			c.buildBlocks()
			c.blksOld, c.rowsOld = false, true
		}
	} else if c.stale || c.rowsOld {
		c.buildRows()
		c.rowsOld, c.blksOld = false, true
	}
}

// load replaces the document with text and starts a new undo history.
func (c *MarkdownEditor) load(text string) {
	c.ed.Reset(text)
	c.collapsed = map[int]bool{}
	c.modal = nil
	c.afterEdit("\x00")
	c.stale = true
	c.after(c.notifyUndo)
}

func (c *MarkdownEditor) freshIDs(n int) []int {
	ids := make([]int, n)
	for i := range ids {
		c.nextID++
		ids[i] = c.nextID
	}
	return ids
}

// afterEdit reparses and carries the line identities over from the text it
// replaces, so a keystroke leaves every other line's nodes alone. The text
// "\x00" stands for a wholesale replacement.
func (c *MarkdownEditor) afterEdit(old string) {
	prev := c.lines
	text := c.ed.Text()
	c.lines = markdown.Parse(text)
	if c.ids == nil || old == "\x00" {
		c.ids = c.freshIDs(len(c.lines))
		clear(c.cache)
		c.stale = true
		return
	}
	same := func(i, j int) bool {
		a, b := prev[i], c.lines[j]
		return old[a.Start:a.End] == text[b.Start:b.End]
	}
	p := 0
	for p < len(prev) && p < len(c.lines) && same(p, p) {
		p++
	}
	s := 0
	for s < len(prev)-p && s < len(c.lines)-p && same(len(prev)-1-s, len(c.lines)-1-s) {
		s++
	}
	ids := make([]int, 0, len(c.lines))
	ids = append(ids, c.ids[:p]...)
	for k := p; k < len(c.lines)-s; k++ {
		if k < len(prev)-s {
			ids = append(ids, c.ids[k])
		} else {
			c.nextID++
			ids = append(ids, c.nextID)
		}
	}
	ids = append(ids, c.ids[len(prev)-s:]...)
	for k := p; k < len(prev)-s; k++ {
		if k >= len(c.lines)-s { // a removed line's cache goes with it
			delete(c.cache, c.ids[k])
		}
	}
	c.ids = ids
	c.stale = true
}

var mdStyleClasses = map[markdown.Style]string{}

// styleClass is the class list of a span: "t" for plain text.
func styleClass(st markdown.Style) string {
	st &^= markdown.Delim
	if s, ok := mdStyleClasses[st]; ok {
		return s
	}
	var b strings.Builder
	for _, p := range []struct {
		s markdown.Style
		n string
	}{
		{markdown.Bold, "b"}, {markdown.Italic, "i"}, {markdown.Code, "c"}, {markdown.CodeTick, "tick"},
		{markdown.Comment, "cm"}, {markdown.CommentMarker, "mk"}, {markdown.Pipe, "pipe"},
		{markdown.LinkText, "lt"}, {markdown.LinkURL, "lu"},
	} {
		if st&p.s != 0 {
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(p.n)
		}
	}
	s := b.String()
	if s == "" {
		s = "t"
	}
	mdStyleClasses[st] = s
	return s
}

func rowClass(l markdown.Line, nl, folded bool) string {
	var b strings.Builder
	b.WriteString("line")
	switch l.Kind {
	case markdown.Heading:
		b.WriteString(" h h")
		b.WriteByte(byte('0' + l.Level))
	case markdown.Bullet:
		b.WriteString(" bullet")
	case markdown.Quote:
		b.WriteString(" quote")
	case markdown.FenceOpen:
		b.WriteString(" code fence open")
	case markdown.FenceClose:
		b.WriteString(" code fence close")
	case markdown.CodeLine:
		b.WriteString(" code")
	}
	if l.Table&markdown.TableRow != 0 {
		b.WriteString(" table")
		if l.Table&markdown.TableFirst != 0 {
			b.WriteString(" tfirst")
		}
		if l.Table&markdown.TableLast != 0 {
			b.WriteString(" tlast")
		}
		if l.Table&markdown.TableSeparator != 0 {
			b.WriteString(" tsep")
		}
	}
	if nl {
		b.WriteString(" nl")
	}
	if folded {
		b.WriteString(" folded")
	}
	return b.String()
}

func relSpans(l markdown.Line) []markdown.Span {
	out := make([]markdown.Span, len(l.Spans))
	for i, s := range l.Spans {
		out[i] = markdown.Span{Start: s.Start - l.Start, End: s.End - l.Start, Style: s.Style}
	}
	return out
}

func sameSpans(a, b []markdown.Span) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// buildSegs splits a line's spans at the selection edges and puts the caret,
// when it is in the line, between the pieces.
func buildSegs(text string, l markdown.Line, selA, selB, caret int) []mdSeg {
	var segs []mdSeg
	add := func(cls, t string) {
		// Neighbours of one class (a bold run and its asterisks) are one node.
		if n := len(segs); n > 0 && !segs[n-1].Caret && segs[n-1].Class == cls {
			segs[n-1].Text += t
			return
		}
		segs = append(segs, mdSeg{Key: len(segs), Class: cls, Text: t})
	}
	caretDone := caret < l.Start || caret > l.End
	putCaret := func() {
		if !caretDone {
			segs = append(segs, mdSeg{Key: len(segs), Caret: true})
			caretDone = true
		}
	}
	for _, sp := range l.Spans {
		cls := styleClass(sp.Style)
		at := sp.Start
		for at < sp.End {
			if at == caret {
				putCaret()
			}
			next := sp.End
			for _, cut := range [...]int{selA, selB, caret} {
				if cut > at && cut < next {
					next = cut
				}
			}
			c := cls
			if at >= selA && next <= selB && selA < selB {
				c += " sel"
			}
			add(c, text[at:next])
			at = next
		}
	}
	if caret == l.End {
		putCaret()
	}
	return segs
}

// buildRows rebuilds the rows on show from the model.
func (c *MarkdownEditor) buildRows() {
	c.stale = false
	text := c.ed.Text()
	sel := c.ed.Selection()
	selA, selB := sel.Start(), sel.End()
	caret := -1
	if c.focused && !c.ReadOnly && sel.Empty() {
		caret = sel.Focus
	}
	hidden := markdown.Hidden(c.lines, c.collapsed)
	rows := make([]mdRow, 0, len(c.lines))
	keyLine := make(map[int]int, len(c.lines))
	for i, l := range c.lines {
		if hidden[i] {
			continue
		}
		id := c.ids[i]
		keyLine[id] = i
		overlap := max(selA, l.Start) < min(selB, l.End)
		nl := selA < selB && selA <= l.End && selB > l.End && i < len(c.lines)-1
		touches := overlap || nl || caret >= l.Start && caret <= l.End
		ch := c.cache[id]
		lineText := text[l.Start:l.End]
		rel := relSpans(l)
		var segs []mdSeg
		if ch != nil && ch.plain && !touches && ch.text == lineText && sameSpans(ch.spans, rel) {
			segs = ch.segs
		} else {
			a, b, cr := selA, selB, caret
			if !touches {
				a, b, cr = -1, -1, -1
			}
			segs = buildSegs(text, l, a, b, cr)
			c.cache[id] = &mdRowCache{text: lineText, spans: rel, plain: !touches, segs: segs}
		}
		folded := l.Kind == markdown.Heading && c.collapsed[i]
		r := mdRow{Key: id, Class: rowClass(l, nl, folded), Segs: segs}
		if l.Kind == markdown.Heading {
			r.Toggle, r.Collapsed = true, folded
			r.ToggleLabel = "Collapse section"
			r.Chevron = "m6 9 6 6 6-6"
			if folded {
				r.ToggleLabel = "Expand section"
				r.Chevron = "m9 18 6-6-6-6"
			}
		}
		if l.Kind == markdown.FenceOpen {
			r.Copy, r.CopyLabel = true, "Copy"
			if c.copied[id] {
				r.CopyLabel = "Copied"
				r.Class += " copied"
			}
		}
		r.Preview = l.Table&markdown.TableFirst != 0
		rows = append(rows, r)
	}
	c.rows = rows
	c.keyLine = keyLine
	if len(c.cache) > 2*len(c.lines)+16 {
		live := make(map[int]*mdRowCache, len(c.lines))
		for _, id := range c.ids {
			if v, ok := c.cache[id]; ok {
				live[id] = v
			}
		}
		c.cache = live
	}
}

// ---- template bindings --------------------------------------------------------

// rowList is the rows on show.
func (c *MarkdownEditor) rowList() []mdRow {
	c.ensure()
	return c.rows
}

// showPlaceholder reports whether the placeholder is on show.
func (c *MarkdownEditor) showPlaceholder() bool {
	c.ensure()
	return c.ed.Text() == "" && c.Placeholder != ""
}

// rootClass is the class list of the root element.
func (c *MarkdownEditor) rootClass() string {
	cl := "md"
	if c.Mode == "autosize" {
		cl += " autosize"
	}
	if c.ReadOnly {
		cl += " readonly"
	}
	if c.rendered() {
		cl += " rendered"
	}
	if c.focused {
		cl += " focused"
	}
	return cl
}

// ariaReadOnly is the aria-readonly value.
func (c *MarkdownEditor) ariaReadOnly() string {
	if c.ReadOnly {
		return "true"
	}
	return "false"
}

// sinkLabel is the accessible name of the text-input element.
func (c *MarkdownEditor) sinkLabel() string {
	if c.Label != "" {
		return c.Label
	}
	if c.Placeholder != "" {
		return c.Placeholder
	}
	return "Markdown text"
}

// hasModal reports whether the table preview is open.
func (c *MarkdownEditor) hasModal() bool { return c.modal != nil }

// modalHead is the header cells of the table preview.
func (c *MarkdownEditor) modalHead() []mdCell {
	if c.modal == nil {
		return nil
	}
	return toCells(c.modal.Header, c.modal.Aligns)
}

// modalBody is the body rows of the table preview.
func (c *MarkdownEditor) modalBody() []mdTableRow {
	if c.modal == nil {
		return nil
	}
	rows := make([]mdTableRow, len(c.modal.Body))
	for i, r := range c.modal.Body {
		rows[i] = mdTableRow{Key: i, Cells: toCells(r, c.modal.Aligns)}
	}
	return rows
}

func toCells(cells [][]markdown.Run, aligns []markdown.Align) []mdCell {
	out := make([]mdCell, len(cells))
	for i, runs := range cells {
		cell := mdCell{Key: i}
		if i < len(aligns) {
			cell.Align = aligns[i].String()
		}
		for k, r := range runs {
			cl := "t"
			if r.Code {
				cl = "code"
			} else if r.Bold && r.Italic {
				cl = "b i"
			} else if r.Bold {
				cl = "b"
			} else if r.Italic {
				cl = "i"
			}
			cell.Runs = append(cell.Runs, mdRun{Key: k, Class: cl, Text: r.Text})
		}
		out[i] = cell
	}
	return out
}

// ---- public API ---------------------------------------------------------------

// Text returns the current text.
func (c *MarkdownEditor) Text() string {
	c.ensure()
	return c.ed.Text()
}

// Load replaces the text and clears the undo history, without calling
// OnInput, as a host does to open another document. Unlike setting Value it
// also loads text equal to the Value the host set before.
func (c *MarkdownEditor) Load(text string) {
	c.ensure()
	c.load(text)
	c.changed(true)
}

// Clear empties the editor and its undo history, as Load("") does.
func (c *MarkdownEditor) Clear() { c.Load("") }

// CanUndo reports whether Undo would do anything; it is false when ReadOnly.
func (c *MarkdownEditor) CanUndo() bool {
	c.ensure()
	return c.ed.CanUndo() && !c.ReadOnly
}

// CanRedo reports whether Redo would do anything; it is false when ReadOnly.
func (c *MarkdownEditor) CanRedo() bool {
	c.ensure()
	return c.ed.CanRedo() && !c.ReadOnly
}

// Undo takes back the last edit or burst of typing. It does nothing when
// ReadOnly or when there is nothing to undo.
func (c *MarkdownEditor) Undo() { c.undoRedo(false) }

// Redo brings back what Undo took back.
func (c *MarkdownEditor) Redo() { c.undoRedo(true) }

func (c *MarkdownEditor) undoRedo(redo bool) {
	c.ensure()
	if c.ReadOnly {
		return
	}
	old := c.ed.Text()
	var ok bool
	if redo {
		ok = c.ed.Redo()
	} else {
		ok = c.ed.Undo()
	}
	if ok {
		c.edited(old)
	}
}

// InsertAtCursor inserts text at the caret, replacing the selection, keeps the
// undo history and calls OnInput. It does nothing when ReadOnly or text is
// empty. With no focus the caret is where it was last, initially the end.
func (c *MarkdownEditor) InsertAtCursor(text string) {
	c.ensure()
	if c.ReadOnly || text == "" {
		return
	}
	old := c.ed.Text()
	if c.ed.Insert(text) {
		c.edited(old)
	}
}

// InsertAtOffset inserts text at byte offset pos (clamped to the text), like
// InsertAtCursor, and leaves the caret after it.
func (c *MarkdownEditor) InsertAtOffset(pos int, text string) {
	c.ensure()
	if c.ReadOnly || text == "" {
		return
	}
	old := c.ed.Text()
	if c.ed.InsertAt(pos, text) {
		c.edited(old)
	}
}

// CursorOffset returns the selection as byte offsets into the text, start
// first; start == end is a caret. ok is false while the editor has no focus.
func (c *MarkdownEditor) CursorOffset() (start, end int, ok bool) {
	c.ensure()
	if !c.focused {
		return 0, 0, false
	}
	s := c.ed.Selection()
	return s.Start(), s.End(), true
}

// Select selects the byte range from anchor to focus (clamped).
func (c *MarkdownEditor) Select(anchor, focus int) {
	c.ensure()
	c.ed.SetSelection(anchor, focus)
	c.changed(true)
}

// Focus moves the keyboard focus into the editor.
func (c *MarkdownEditor) Focus() { _ = c.Sink.Focus() }

// ---- editing plumbing ---------------------------------------------------------

// edited finishes an edit made in the editor: it reparses, tells the host and
// schedules the debounced change.
func (c *MarkdownEditor) edited(old string) {
	text := c.ed.Text()
	if text != old {
		c.afterEdit(old)
		if c.OnInput != nil {
			c.OnInput(text)
		}
		c.scheduleChange()
	}
	c.changed(true)
	c.notifyUndo()
}

// changed marks the view stale after the selection or the text moved; reveal
// scrolls the caret into view once it is drawn.
func (c *MarkdownEditor) changed(reveal bool) {
	c.stale = true
	if reveal && !c.reveal {
		c.reveal = true
		c.after(c.revealCaret)
	}
	setState(&c.Base, &c.rev, c.rev+1)
}

// revealCaret scrolls the editor the least that shows the caret. It measures
// and scrolls itself instead of asking for scrollIntoView, because a host may
// align the element to the top of the view, which would jump the text on
// every key.
func (c *MarkdownEditor) revealCaret() {
	c.reveal = false
	cr, ok1, err1 := c.Caret.Rect()
	sr, ok2, err2 := c.Scroll.Rect()
	m, ok3, err3 := c.Scroll.ScrollMetrics()
	if err1 != nil || err2 != nil || err3 != nil || !ok1 || !ok2 || !ok3 {
		return
	}
	const margin = 4.0
	top, bottom := sr.Y, sr.Y+m.ClientHeight
	dy := 0.0
	switch {
	case cr.Y < top+margin:
		dy = cr.Y - top - margin
	case cr.Y+cr.H > bottom-margin:
		dy = cr.Y + cr.H - bottom + margin
	}
	if dy != 0 {
		to := max(m.ScrollTop+dy, 0)
		_ = c.Scroll.ScrollTo(nil, &to, oneui.BehaviorInstant)
	}
}

func (c *MarkdownEditor) notifyUndo() {
	if c.ed == nil {
		return
	}
	u := [2]bool{c.CanUndo(), c.CanRedo()}
	if u == c.lastUndo {
		return
	}
	c.lastUndo = u
	if c.OnUndoState != nil {
		c.OnUndoState(u[0], u[1])
	}
}

func (c *MarkdownEditor) scheduleChange() {
	if c.changeT != nil {
		c.changeT.Stop()
		c.changeT = nil
	}
	d := time.Duration(c.DebounceMs) * time.Millisecond
	if c.DebounceMs == 0 {
		d = mdChangeDelay
	}
	fire := func() {
		c.changeT = nil
		if c.OnChange != nil {
			c.OnChange(c.ed.Text())
		}
	}
	if d < 0 {
		fire()
		return
	}
	if t, err := c.SetTimeout(d, fire); err == nil {
		c.changeT = t
	}
}

// OnDisposed stops the timers.
func (c *MarkdownEditor) OnDisposed() {
	if c.changeT != nil {
		c.changeT.Stop()
	}
	if c.copiedT != nil {
		c.copiedT.Stop()
	}
}

// after runs fn once the current change set has been applied.
func (c *MarkdownEditor) after(fn func()) {
	if ctx := c.Context(); ctx != nil {
		ctx.AfterCommit(fn)
	}
}
