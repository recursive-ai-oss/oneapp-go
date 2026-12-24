package kit

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/oneuitest"
)

// fakeClip is a Clipboard that records writes and reads asynchronously.
type fakeClip struct {
	text    string
	pending []func()
}

func (f *fakeClip) ReadText(fn func(string)) { f.pending = append(f.pending, func() { fn(f.text) }) }
func (f *fakeClip) WriteText(s string)       { f.text = s }
func (f *fakeClip) flush() {
	p := f.pending
	f.pending = nil
	for _, fn := range p {
		fn()
	}
}

type mdHarness struct {
	t      *testing.T
	ed     *MarkdownEditor
	page   *oneuitest.Page
	clip   *fakeClip
	inputs []string
	change []string
	submit []string
	undo   [][2]bool
}

func newMD(t *testing.T, setup func(*MarkdownEditor)) *mdHarness {
	h := &mdHarness{t: t, clip: &fakeClip{}}
	h.ed = &MarkdownEditor{Clipboard: &ClipboardSource{h.clip}}
	h.ed.OnInput = func(s string) { h.inputs = append(h.inputs, s) }
	h.ed.OnChange = func(s string) { h.change = append(h.change, s) }
	h.ed.OnSubmit = func(s string) { h.submit = append(h.submit, s) }
	h.ed.OnUndoState = func(u, r bool) { h.undo = append(h.undo, [2]bool{u, r}) }
	if setup != nil {
		setup(h.ed)
	}
	h.page = oneuitest.Mount(t, h.ed)
	return h
}

func (h *mdHarness) focus() { h.page.Click(".sink") }

func (h *mdHarness) key(k string, mods ...changeset.Modifiers) {
	h.t.Helper()
	var m changeset.Modifiers
	for _, x := range mods {
		m |= x
	}
	if err := h.page.Doc.PressOn(".sink", k, m); err != nil {
		h.t.Fatal(err)
	}
	if err := h.page.Ctx.Commit(); err != nil {
		h.t.Fatal(err)
	}
}

func (h *mdHarness) typ(s string) {
	h.t.Helper()
	for _, r := range s {
		h.page.Type(".sink", string(r))
	}
}

func (h *mdHarness) text() string { return h.ed.Text() }

func (h *mdHarness) caretCount() int { return strings.Count(h.html(), `class="caret"`) }

var scopeAttr = regexp.MustCompile(` data-oui-[0-9a-f]+=""`)

// html is the document's markup without the style-scoping attributes.
func (h *mdHarness) html() string { return scopeAttr.ReplaceAllString(h.page.HTML(), "") }

func TestMarkdownRenders(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) {
		e.Value = "# Title\n\nSome **bold** and `code`\n- item\n```go\nx := 1\n```\n| a | b |\n|---|---|\n| 1 | 2 |"
	})
	html := h.html()
	for _, want := range []string{`class="line h h1"`, `class="b">**bold**`, `class="c">code`, `class="line bullet"`, `class="line code fence open"`, `class="line code"`, `class="line table tfirst"`, `class="line table tlast"`, `aria-readonly="false"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in\n%s", want, html)
		}
	}
	if got := strings.Count(html, `class="line`); got != 10 {
		t.Errorf("rows = %d, want 10", got)
	}
	if h.caretCount() != 0 {
		t.Error("caret drawn without focus")
	}
}

func TestMarkdownTyping(t *testing.T) {
	h := newMD(t, nil)
	h.focus()
	if h.caretCount() != 1 {
		t.Fatalf("caret count = %d", h.caretCount())
	}
	h.typ("hi")
	if h.text() != "hi" || h.ed.Value != "" {
		t.Fatalf("text %q value %q (edits leave the host's Value alone)", h.text(), h.ed.Value)
	}
	if len(h.inputs) != 2 || h.inputs[1] != "hi" {
		t.Errorf("OnInput = %v", h.inputs)
	}
	if n, _ := h.page.Doc.Query(".sink"); n != nil {
		if v, _ := n.Property("value"); v != "" {
			t.Errorf("the input element keeps %q; it must be emptied", v)
		}
	}
	if len(h.change) != 0 {
		t.Error("OnChange fired before the debounce")
	}
	h.page.Advance(499 * time.Millisecond)
	if len(h.change) != 0 {
		t.Error("OnChange fired early")
	}
	h.page.Advance(2 * time.Millisecond)
	if len(h.change) != 1 || h.change[0] != "hi" {
		t.Errorf("OnChange = %v", h.change)
	}
	// A new edit restarts the wait.
	h.typ("!")
	h.page.Advance(300 * time.Millisecond)
	h.typ("!")
	h.page.Advance(300 * time.Millisecond)
	if len(h.change) != 1 {
		t.Errorf("debounce did not restart: %v", h.change)
	}
	h.page.Advance(300 * time.Millisecond)
	if len(h.change) != 2 || h.change[1] != "hi!!" {
		t.Errorf("OnChange = %v", h.change)
	}
}

func TestMarkdownDebounceOptions(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.DebounceMs = -1 })
	h.focus()
	h.typ("a")
	if len(h.change) != 1 {
		t.Errorf("negative debounce should fire at once: %v", h.change)
	}
	h = newMD(t, func(e *MarkdownEditor) { e.DebounceMs = 50 })
	h.focus()
	h.typ("a")
	h.page.Advance(51 * time.Millisecond)
	if len(h.change) != 1 {
		t.Errorf("50 ms debounce: %v", h.change)
	}
}

func TestMarkdownBulletKeys(t *testing.T) {
	h := newMD(t, nil)
	h.focus()
	h.typ("- one")
	h.key("Enter")
	if h.text() != "- one\n- " {
		t.Fatalf("enter continues the list: %q", h.text())
	}
	h.typ("two")
	h.key("Enter")
	h.key("Enter") // empty bullet: marker removed
	if h.text() != "- one\n- two\n" {
		t.Fatalf("empty bullet: %q", h.text())
	}
	h.typ("- x")
	h.key("Home")
	h.key("ArrowRight")
	h.key("ArrowRight")
	h.key("Backspace") // right after the marker: marker and indent go
	if h.text() != "- one\n- two\nx" {
		t.Fatalf("backspace after marker: %q", h.text())
	}
	h.key("Enter", changeset.ModShift)
	if h.text() != "- one\n- two\n\nx" {
		t.Errorf("shift+enter: %q", h.text())
	}
}

func TestMarkdownTabAndMoveLines(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "a\nb\nc" })
	h.focus()
	h.key("Tab")
	if h.text() != "a\nb\n  c" {
		t.Fatalf("tab: %q", h.text())
	}
	h.key("Tab", changeset.ModShift)
	h.key("ArrowUp", changeset.ModAlt)
	if h.text() != "a\nc\nb" {
		t.Fatalf("alt+up: %q", h.text())
	}
	h.key("ArrowDown", changeset.ModAlt)
	if h.text() != "a\nb\nc" {
		t.Fatalf("alt+down: %q", h.text())
	}
}

func TestMarkdownUndoRedo(t *testing.T) {
	now := time.Unix(0, 0)
	h := newMD(t, func(e *MarkdownEditor) { e.clock = func() time.Time { return now } })
	h.focus()
	h.typ("one")
	now = now.Add(2 * time.Second)
	h.typ(" two")
	h.key("z", changeset.ModControl)
	if h.text() != "one" {
		t.Fatalf("undo: %q", h.text())
	}
	h.key("Z", changeset.ModControl, changeset.ModShift)
	if h.text() != "one two" {
		t.Fatalf("redo: %q", h.text())
	}
	h.key("z", changeset.ModControl)
	h.key("y", changeset.ModControl)
	if h.text() != "one two" {
		t.Fatalf("ctrl+y: %q", h.text())
	}
	if !h.ed.CanUndo() || h.ed.CanRedo() {
		t.Error("undo state")
	}
	last := h.undo[len(h.undo)-1]
	if last != [2]bool{true, false} {
		t.Errorf("OnUndoState last = %v (all %v)", last, h.undo)
	}
	// Setting Value from outside starts a new history and is not an input.
	n := len(h.inputs)
	h.ed.SetValue("fresh")
	h.page.Ctx.Commit()
	if h.text() != "fresh" || h.ed.CanUndo() || len(h.inputs) != n {
		t.Errorf("external value: %q undo=%v inputs %d->%d", h.text(), h.ed.CanUndo(), n, len(h.inputs))
	}
	if !strings.Contains(h.html(), "fresh") {
		t.Error("not rendered")
	}
}

func TestMarkdownValueSemantics(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "start" })
	h.focus()
	h.typ("!")
	// A host that re-asserts the Value it set before (a parent that
	// re-evaluates "Value={Initial()}" on every update) must not undo edits.
	h.ed.SetValue("start")
	h.page.Ctx.Commit()
	if h.text() != "start!" {
		t.Fatalf("re-asserted value reset the editor: %q", h.text())
	}
	// A host that mirrors OnInput into Value changes nothing either: no reset,
	// so the undo history and the caret survive.
	h.ed.SetValue("start!")
	h.page.Ctx.Commit()
	if h.text() != "start!" || !h.ed.CanUndo() {
		t.Fatalf("mirrored value reset the editor: %q undo=%v", h.text(), h.ed.CanUndo())
	}
	// A different Value loads.
	h.ed.SetValue("other")
	h.page.Ctx.Commit()
	if h.text() != "other" || h.ed.CanUndo() {
		t.Fatalf("new value: %q", h.text())
	}
	// Load takes text equal to the Value set before.
	h.typ("?")
	h.ed.Load("other")
	if h.text() != "other" {
		t.Fatalf("Load: %q", h.text())
	}
}

func TestMarkdownCommentAutoClose(t *testing.T) {
	h := newMD(t, nil)
	h.focus()
	h.typ(">>")
	if h.text() != ">><<" {
		t.Fatalf("auto close: %q", h.text())
	}
	h.key("Escape")
	if h.text() != ">>" {
		t.Fatalf("escape: %q", h.text())
	}
	h.typ(" note")
	if !strings.Contains(h.html(), `class="cm"`) {
		t.Error("open comment not styled")
	}
}

func TestMarkdownSubmit(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Mode = "autosize"; e.SubmitOnModEnter = true })
	h.focus()
	h.typ("send me")
	h.key("Enter", changeset.ModControl)
	h.key("Enter", changeset.ModMeta)
	if len(h.submit) != 2 || h.submit[0] != "send me" || h.text() != "send me" {
		t.Errorf("submit %v text %q", h.submit, h.text())
	}
	h.key("Enter") // plain Enter still makes a newline
	if h.text() != "send me\n" {
		t.Errorf("plain enter: %q", h.text())
	}
	if !strings.Contains(h.html(), `class="md autosize`) {
		t.Error("autosize class")
	}
	h = newMD(t, func(e *MarkdownEditor) { e.SubmitOnEnter = true })
	h.focus()
	h.typ("x")
	h.key("Enter")
	h.key("Enter", changeset.ModShift)
	if len(h.submit) != 1 || h.text() != "x\n" {
		t.Errorf("submit on enter: %v %q", h.submit, h.text())
	}
}

// Source keeps a read-only editor showing the styled markdown.
func TestMarkdownReadOnlySource(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.ReadOnly, e.Source = true, true; e.Value = "**body**\n- a" })
	h.focus()
	h.typ("zzz")
	h.key("Backspace")
	h.key("Enter")
	h.key("z", changeset.ModControl)
	if h.text() != "**body**\n- a" || len(h.inputs) != 0 {
		t.Errorf("read-only changed: %q %v", h.text(), h.inputs)
	}
	if h.ed.CanUndo() {
		t.Error("CanUndo while read-only")
	}
	if !strings.Contains(h.html(), `aria-readonly="true"`) || h.caretCount() != 0 {
		t.Error("read-only attributes or caret")
	}
	// Selecting and copying still work.
	h.key("a", changeset.ModControl)
	h.key("c", changeset.ModControl)
	if h.clip.text != "**body**\n- a" {
		t.Errorf("copied %q", h.clip.text)
	}
	if !strings.Contains(h.html(), `class="b sel"`) {
		t.Errorf("selection not drawn:\n%s", h.html())
	}
	// Submit works in read-only too.
	h.ed.SubmitOnEnter = true
	h.key("Enter")
	if len(h.submit) != 1 {
		t.Error("submit in read-only")
	}
	h.ed.InsertAtCursor("x")
	if h.text() != "**body**\n- a" {
		t.Error("InsertAtCursor edited a read-only editor")
	}
}

func TestMarkdownClipboard(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "hello world" })
	h.focus()
	h.key("a", changeset.ModControl)
	h.key("x", changeset.ModControl)
	if h.clip.text != "hello world" || h.text() != "" {
		t.Fatalf("cut: clip %q text %q", h.clip.text, h.text())
	}
	h.clip.text = "pasted\r\ntext"
	h.key("v", changeset.ModControl)
	if h.text() != "" {
		t.Error("paste must wait for the clipboard to answer")
	}
	h.clip.flush()
	h.page.Ctx.Commit()
	if h.text() != "pasted\ntext" {
		t.Errorf("paste: %q", h.text())
	}
	h.key("z", changeset.ModControl)
	if h.text() != "" {
		t.Errorf("paste is one undo step: %q", h.text())
	}
}

func TestMarkdownFoldHeadings(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "# A\nx\n## B\ny\n# C\nz" })
	if n := strings.Count(h.html(), `class="line`); n != 6 {
		t.Fatalf("rows = %d", n)
	}
	h.page.Click(".toggle") // first heading
	html := h.html()
	if n := strings.Count(html, `class="line`); n != 3 || !strings.Contains(html, "folded") {
		t.Errorf("after folding A: %d rows\n%s", n, html)
	}
	if strings.Contains(html, ">y<") {
		t.Error("folded text still shown")
	}
	h.page.Click(".toggle") // unfold
	if n := strings.Count(h.html(), `class="line`); n != 6 {
		t.Errorf("after unfolding: %d rows", n)
	}
	// The text is untouched by folding.
	if h.text() != "# A\nx\n## B\ny\n# C\nz" {
		t.Error("fold changed the text")
	}
}

func TestMarkdownCopyCode(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "```sh\nls -l\necho hi\n```\nafter" })
	h.page.Click(".copy")
	if h.clip.text != "ls -l\necho hi" {
		t.Errorf("copied %q", h.clip.text)
	}
	if !strings.Contains(h.html(), "Copied") {
		t.Error("no Copied label")
	}
	h.page.Advance(1300 * time.Millisecond)
	if strings.Contains(h.html(), "Copied") {
		t.Error("Copied label stays")
	}
}

func TestMarkdownTablePreview(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) {
		e.Value = "| Name | Qty |\n|:--|--:|\n| **a** | `1` |\n| b | _2_ |"
	})
	if strings.Contains(h.html(), "<table") {
		t.Fatal("preview open at start")
	}
	h.page.Click(".expand")
	html := h.html()
	for _, want := range []string{"<table>", `<th data-align="left">`, `<td data-align="right">`, `class="b">a`, `class="code">1`, `class="i">2`, "Table preview"} {
		if !strings.Contains(html, want) {
			t.Errorf("preview lacks %s\n%s", want, html)
		}
	}
	h.key("Escape")
	if strings.Contains(h.html(), "<table") {
		t.Error("Escape did not close the preview")
	}
	h.page.Click(".expand")
	h.page.Click(".modal-close")
	if strings.Contains(h.html(), "<table") {
		t.Error("close button")
	}
}

func TestMarkdownAPI(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "ab" })
	if _, _, ok := h.ed.CursorOffset(); ok {
		t.Error("cursor offset without focus")
	}
	h.focus()
	if s, e, ok := h.ed.CursorOffset(); !ok || s != 2 || e != 2 {
		t.Errorf("CursorOffset = %d %d %v", s, e, ok)
	}
	h.ed.InsertAtOffset(1, "X")
	h.ed.InsertAtCursor("Y")
	if h.text() != "aXYb" {
		t.Errorf("text %q", h.text())
	}
	h.ed.Select(0, 1)
	if s, e, _ := h.ed.CursorOffset(); s != 0 || e != 1 {
		t.Error("Select")
	}
	h.ed.Undo()
	h.ed.Undo()
	if h.text() != "ab" {
		t.Errorf("undo via API: %q", h.text())
	}
	h.ed.Redo()
	h.ed.Clear()
	if h.text() != "" || h.ed.CanUndo() {
		t.Error("Clear")
	}
}

func TestMarkdownPlaceholder(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Placeholder = "Type here" })
	if !strings.Contains(h.html(), `class="placeholder"`) {
		t.Error("placeholder hidden while empty")
	}
	h.focus()
	h.typ("x")
	if strings.Contains(h.html(), `class="placeholder"`) {
		t.Error("placeholder stays")
	}
}

func TestMarkdownIdentityKeepsOtherRows(t *testing.T) {
	// Typing in one line must not rebuild the rows around it.
	var doc []string
	for i := 0; i < 50; i++ {
		doc = append(doc, "line number text")
	}
	h := newMD(t, func(e *MarkdownEditor) { e.Value = strings.Join(doc, "\n") })
	h.focus()
	h.page.Doc.ClearCommits()
	h.typ("x")
	ops := 0
	for _, cs := range h.page.Doc.Commits() {
		ops += len(cs.Changes)
	}
	if ops > 12 {
		t.Errorf("one typed character changed %d nodes", ops)
	}
}

// boxes gives the editor a fixed geometry: 10 px cells, a 200 px wide content
// box and 20 px rows stacked from y = 100.
func (h *mdHarness) boxes(rows int) {
	h.t.Helper()
	d := h.page.Doc
	must := func(err error) {
		h.t.Helper()
		if err != nil {
			h.t.Fatal(err)
		}
	}
	must(d.SetBox(".probe", changeset.Rect{X: 0, Y: 0, W: 100, H: 20}))
	must(d.SetBox(".content", changeset.Rect{X: 50, Y: 100, W: 200, H: float64(rows) * 20}))
	must(d.SetBox(".scroll", changeset.Rect{X: 50, Y: 100, W: 200, H: 60}))
	must(d.SetScrollMetrics(".scroll", changeset.ScrollMetrics{ClientHeight: 60}))
}

func (h *mdHarness) setRowBox(nth int, y, hgt float64) {
	h.t.Helper()
	if err := h.page.Doc.SetBox(".line:nth-child("+strconv.Itoa(nth)+")", changeset.Rect{X: 50, Y: y, W: 200, H: hgt}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *mdHarness) mouse(typ string, nth int, x, y float64, buttons int) {
	h.t.Helper()
	ev := changeset.Event{Type: typ, ClientX: x, ClientY: y, Buttons: buttons}
	if _, err := h.page.Doc.Dispatch(".line:nth-child("+strconv.Itoa(nth)+")", ev); err != nil {
		h.t.Fatal(err)
	}
	if err := h.page.Ctx.Commit(); err != nil {
		h.t.Fatal(err)
	}
}

func TestMarkdownPointerPlacesCaret(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "abcdef\nsecond line here\n# Title" })
	h.boxes(3)
	h.setRowBox(1, 100, 20)
	h.setRowBox(2, 120, 20)
	h.setRowBox(3, 140, 20)
	// Cells are 10 px wide: x = 50 + 10*n is the boundary before the n'th character.
	h.mouse("mousedown", 1, 50+10*3+2, 110, 0)
	if s, e, ok := h.ed.CursorOffset(); !ok || s != 3 || e != 3 {
		t.Errorf("click in row 1: %d %d %v", s, e, ok)
	}
	h.mouse("mousedown", 1, 50+10*3+8, 110, 0) // nearer to the next boundary
	if s, _, _ := h.ed.CursorOffset(); s != 4 {
		t.Errorf("round to the nearest boundary: %d", s)
	}
	h.mouse("mousedown", 2, 50+10*2, 130, 0)
	if s, _, _ := h.ed.CursorOffset(); s != 7+2 {
		t.Errorf("click in row 2: %d", s)
	}
	h.mouse("mousedown", 1, 500, 110, 0) // past the end of the text: end of the line
	if s, _, _ := h.ed.CursorOffset(); s != 6 {
		t.Errorf("click right of the text: %d", s)
	}
	// Dragging extends from where the press began.
	h.mouse("mousedown", 1, 50+10, 110, 0)
	h.mouse("mousemove", 2, 50+10*4, 130, 1)
	if s, e, _ := h.ed.CursorOffset(); s != 1 || e != 7+4 {
		t.Errorf("drag: %d %d", s, e)
	}
	if !strings.Contains(h.html(), `class="line nl"`) || !strings.Contains(h.html(), "sel") {
		t.Errorf("selection not drawn:\n%s", h.html())
	}
	// Moves with no button held change nothing.
	h.mouse("mousemove", 1, 50+10*5, 110, 0)
	if s, e, _ := h.ed.CursorOffset(); s != 1 || e != 11 {
		t.Errorf("hover moved the selection: %d %d", s, e)
	}
	// Double and triple presses select a word and a line.
	h.ed.clock = nil
	h.mouse("mousedown", 2, 50+10*9, 130, 0)
	h.mouse("mousedown", 2, 50+10*9, 130, 0)
	if got := h.ed.ed.SelectedText(); got != "line" {
		t.Errorf("double press selected %q", got)
	}
	h.mouse("mousedown", 2, 50+10*9, 130, 0)
	if got := h.ed.ed.SelectedText(); got != "second line here" {
		t.Errorf("triple press selected %q", got)
	}
	// A heading's cells are 1.55 times wider.
	h.mouse("mousedown", 3, 50+15.5*4+1, 150, 0)
	if s, _, _ := h.ed.CursorOffset(); s != 7+17+4 {
		t.Errorf("heading cell width: %d", s)
	}
}

func TestMarkdownPointerWrappedRows(t *testing.T) {
	// 200 px at 10 px a cell is 20 cells a row: a 45-character line has 3 rows.
	long := strings.Repeat("0123456789", 4) + "abcde"
	h := newMD(t, func(e *MarkdownEditor) { e.Value = long })
	h.boxes(3)
	h.setRowBox(1, 100, 60)
	h.mouse("mousedown", 1, 50+10*3, 100+30, 0) // row 2, column 3
	if s, _, _ := h.ed.CursorOffset(); s != 20+3 {
		t.Errorf("second row: %d", s)
	}
	h.mouse("mousedown", 1, 50+10*100, 100+50, 0) // far right of the last row
	if s, _, _ := h.ed.CursorOffset(); s != len(long) {
		t.Errorf("last row end: %d", s)
	}
	h.mouse("mousedown", 1, 50+10*100, 100+10, 0) // far right of the first row: before the wrap
	if s, _, _ := h.ed.CursorOffset(); s != 19 {
		t.Errorf("wrapped row end: %d", s)
	}
	// Down moves by a wrapped row.
	h.mouse("mousedown", 1, 50+10*5, 100+10, 0)
	h.key("ArrowDown")
	if s, _, _ := h.ed.CursorOffset(); s != 25 {
		t.Errorf("arrow down in a wrapped line: %d", s)
	}
}

func TestMarkdownRevealCaretScrolls(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "a\nb\nc\nd\ne\nf" })
	h.boxes(6)
	h.focus()
	// The caret is 150 px below the top of a 60 px view: it must scroll.
	h.page.Doc.ClearCommits()
	if err := h.page.Doc.SetBox(".caret", changeset.Rect{X: 60, Y: 250, W: 0, H: 16}); err != nil {
		t.Fatal(err)
	}
	h.key("End", changeset.ModControl)
	var scrolled bool
	for _, cs := range h.page.Doc.Commits() {
		for _, c := range cs.Changes {
			if c.Kind == changeset.ScrollTo {
				scrolled = true
			}
		}
	}
	if !scrolled {
		t.Error("caret below the view did not scroll")
	}
}

const mdRenderedDoc = "# Title\n\nSome **bold** and a [link](https://example.org/x).\n\n- one\n1. two\n\n> quote\n\n```go\nx := 1\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |"

// A read-only editor shows the document, not its source.
func TestMarkdownRenderedReadOnly(t *testing.T) {
	var opened []string
	h := newMD(t, func(e *MarkdownEditor) {
		e.ReadOnly, e.Value = true, mdRenderedDoc
		e.OnLink = func(u string) { opened = append(opened, u) }
	})
	html := h.html()
	for _, want := range []string{`class="rb h h1"`, `role="heading"`, `aria-level="1"`, `<span class="b">bold</span>`, `class="a"`, `role="link"`,
		`class="rb item d0"`, `<span class="marker">•</span>`, `<span class="marker">1.</span>`, `class="rb quote"`, `class="cb">x := 1`, `class="rtable"`, `<th`, `<td`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in\n%s", want, html)
		}
	}
	for _, gone := range []string{"# Title", "**bold**", "](https", "```", "|---|"} {
		if strings.Contains(html, gone) {
			t.Errorf("source %q is shown:\n%s", gone, html)
		}
	}
	if strings.Contains(html, `class="line`) {
		t.Error("source rows are present")
	}
	// A click on the link hands its address to the host.
	h.page.Click(".a")
	if len(opened) != 1 || opened[0] != "https://example.org/x" {
		t.Errorf("OnLink got %v", opened)
	}
	// The copy button copies the code body.
	h.page.Click(".copy")
	if h.clip.text != "x := 1" || !strings.Contains(h.html(), "Copied") {
		t.Errorf("code copy: %q", h.clip.text)
	}
}

// Pressing selects a block, dragging extends the range, and copying gives the
// markdown the blocks came from.
func TestMarkdownRenderedSelection(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.ReadOnly, e.Value = true, mdRenderedDoc })
	h.focus()
	block := func(nth int, typ string, buttons int) {
		h.t.Helper()
		if _, err := h.page.Doc.Dispatch(".rb:nth-child("+strconv.Itoa(nth)+")", changeset.Event{Type: typ, Buttons: buttons}); err != nil {
			h.t.Fatal(err)
		}
		if err := h.page.Ctx.Commit(); err != nil {
			h.t.Fatal(err)
		}
	}
	block(3, "mousedown", 1) // the list item "one"
	block(4, "mousemove", 1) // through "two"
	h.key("c", changeset.ModControl)
	if h.clip.text != "- one\n1. two" {
		t.Errorf("copied %q", h.clip.text)
	}
	if n := strings.Count(h.html(), " sel\""); n != 2 {
		t.Errorf("%d blocks drawn selected, want 2", n)
	}
	h.key("Escape")
	if strings.Contains(h.html(), " sel\"") {
		t.Error("Escape kept the selection")
	}
	h.key("a", changeset.ModControl)
	h.key("c", changeset.ModControl)
	if h.clip.text != mdRenderedDoc {
		t.Errorf("select all copied %q", h.clip.text)
	}
	if h.text() != mdRenderedDoc || len(h.inputs) != 0 {
		t.Error("the text changed")
	}
}

// Switching between the two views keeps both right.
func TestMarkdownRenderedToggle(t *testing.T) {
	h := newMD(t, func(e *MarkdownEditor) { e.Value = "**x**" })
	if !strings.Contains(h.html(), `class="line`) {
		t.Fatal("editable editor shows no rows")
	}
	h.ed.SetReadOnly(true)
	if err := h.page.Ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if html := h.html(); !strings.Contains(html, `class="rb para"`) || strings.Contains(html, `class="line`) {
		t.Fatalf("not rendered after ReadOnly:\n%s", html)
	}
	h.ed.SetReadOnly(false)
	if err := h.page.Ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.html(), `class="line`) {
		t.Fatalf("rows missing after ReadOnly is off:\n%s", h.html())
	}
}
