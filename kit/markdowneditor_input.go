package kit

import (
	"math"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/oneapp/internal/mdtext"
	"recursiveai.org/go/oneapp/kit/markdown"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ---- focus and text input -----------------------------------------------------

// gotFocus handles the text-input element gaining focus.
func (c *MarkdownEditor) gotFocus() {
	c.ensure()
	c.focused = true
	c.changed(false)
	if c.OnFocus != nil {
		c.OnFocus()
	}
}

// lostFocus handles the text-input element losing focus.
func (c *MarkdownEditor) lostFocus() {
	c.ensure()
	c.focused = false
	c.changed(false)
	if c.OnBlur != nil {
		c.OnBlur()
	}
}

// typed handles text the platform delivered to the text-input element: typed
// characters, composed text from an input method and pasted text. The element
// is only a doorway for input, so it is emptied again at once and the editor's
// own text is the document.
func (c *MarkdownEditor) typed(e *oneui.Event) {
	c.ensure()
	if e.Value != "" {
		c.Context().SetProperty(e.Target, "value", "")
	}
	if c.ReadOnly || e.Value == "" {
		return
	}
	old := c.ed.Text()
	c.ed.Insert(e.Value)
	c.edited(old)
}

// ---- keys ---------------------------------------------------------------------

// key handles a key press anywhere in the editor.
//
// The editor edits its own text, so every key it uses is cancelled here and
// the rest, the ones that make characters, are left to reach the text-input
// element and come back through Typed.
func (c *MarkdownEditor) key(e *oneui.Event) {
	c.ensure()
	m := e.Modifiers
	ctrl := m&(changeset.ModControl|changeset.ModMeta) != 0
	shift := m&changeset.ModShift != 0
	alt := m&changeset.ModAlt != 0
	key := e.Key
	use := func() { e.PreventDefault() }

	if c.modal != nil {
		if key == "Escape" {
			use()
			c.CloseModal()
		}
		return
	}
	if key == "Enter" {
		submit := (c.SubmitOnModEnter && ctrl && !shift && !alt) || (c.SubmitOnEnter && !ctrl && !shift && !alt)
		if submit {
			use()
			if c.OnSubmit != nil {
				c.OnSubmit(c.ed.Text())
			}
			return
		}
	}

	if c.rendered() {
		c.renderedKey(e)
		return
	}

	// Moving and selecting work in a read-only editor too.
	switch {
	case key == "ArrowLeft" || key == "Left":
		use()
		c.move(markdown.Left, markdown.WordLeft, ctrl, shift)
		return
	case key == "ArrowRight" || key == "Right":
		use()
		c.move(markdown.Right, markdown.WordRight, ctrl, shift)
		return
	case (key == "ArrowUp" || key == "Up") && alt && !ctrl && !shift:
		use()
		c.edit(func() bool { return !c.ReadOnly && c.ed.MoveLines(true) })
		return
	case (key == "ArrowDown" || key == "Down") && alt && !ctrl && !shift:
		use()
		c.edit(func() bool { return !c.ReadOnly && c.ed.MoveLines(false) })
		return
	case key == "ArrowUp" || key == "Up":
		use()
		c.vertical(-1, shift)
		return
	case key == "ArrowDown" || key == "Down":
		use()
		c.vertical(1, shift)
		return
	case key == "PageUp":
		use()
		c.vertical(-c.pageRows(), shift)
		return
	case key == "PageDown":
		use()
		c.vertical(c.pageRows(), shift)
		return
	case key == "Home":
		use()
		c.moveTo(pick(ctrl, markdown.DocStart, markdown.LineHome), shift)
		return
	case key == "End":
		use()
		c.moveTo(pick(ctrl, markdown.DocEnd, markdown.LineEndOf), shift)
		return
	case ctrl && (key == "a" || key == "A") && !alt:
		use()
		c.ed.SelectAll()
		c.changed(false)
		return
	case ctrl && (key == "c" || key == "C") && !alt && !shift:
		use()
		c.copySelection()
		return
	}
	if c.ReadOnly {
		if ctrl {
			use()
		}
		return
	}

	switch {
	case key == "Escape":
		if c.ed.AutoClosePending() {
			use()
			c.edit(c.ed.CancelAutoClose)
		}
	case ctrl && (key == "z" || key == "Z") && !shift && !alt:
		use()
		c.Undo()
	case ctrl && (key == "Z" || key == "z" && shift) && !alt, ctrl && (key == "y" || key == "Y") && !alt:
		use()
		c.Redo()
	case ctrl && (key == "b" || key == "B" || key == "i" || key == "I" || key == "u" || key == "U"):
		use() // no rich-text shortcuts: the text is the markup
	case ctrl && (key == "x" || key == "X") && !alt:
		use()
		c.cutSelection()
	case ctrl && (key == "v" || key == "V") && !alt:
		use()
		c.paste()
	case key == "Tab":
		use()
		if shift {
			c.edit(c.ed.Outdent)
		} else {
			c.edit(c.ed.Indent)
		}
	case key == "Enter":
		use()
		if shift || ctrl || alt {
			c.edit(func() bool { return c.ed.Insert("\n") })
			return
		}
		c.edit(func() bool { return c.ed.Newline() || c.ed.Insert("\n") })
	case key == "Backspace":
		use()
		if ctrl {
			c.edit(func() bool { return c.ed.DeleteWord(true) })
		} else {
			c.edit(c.ed.Backspace)
		}
	case key == "Delete":
		use()
		if ctrl {
			c.edit(func() bool { return c.ed.DeleteWord(false) })
		} else {
			c.edit(c.ed.Delete)
		}
	case ctrl || alt:
		// Other shortcuts are not text; keep them out of the input element.
		use()
	}
}

func pick(c bool, a, b markdown.Motion) markdown.Motion {
	if c {
		return a
	}
	return b
}

// edit runs a command, then reports the edit it made, if any.
func (c *MarkdownEditor) edit(fn func() bool) {
	old := c.ed.Text()
	fn()
	c.edited(old)
}

func (c *MarkdownEditor) move(m, word markdown.Motion, ctrl, extend bool) {
	if ctrl {
		m = word
	}
	c.moveTo(m, extend)
}

func (c *MarkdownEditor) moveTo(m markdown.Motion, extend bool) {
	c.ed.Move(m, extend)
	c.changed(true)
}

func (c *MarkdownEditor) vertical(rows int, extend bool) {
	c.ed.MoveVertical(rows, c.wrapper(), extend)
	c.changed(true)
}

// pageRows is how many rows PageUp and PageDown move: the rows in view, less one.
func (c *MarkdownEditor) pageRows() int {
	m, ok, err := c.Scroll.ScrollMetrics()
	r, ok2, err2 := c.Probe.Rect()
	if err != nil || err2 != nil || !ok || !ok2 || r.H <= 0 {
		return 10
	}
	return max(1, int(m.ClientHeight/r.H)-1)
}

// ---- clipboard ----------------------------------------------------------------

func (c *MarkdownEditor) copySelection() {
	if s := c.ed.SelectedText(); s != "" {
		c.clip().WriteText(s)
	}
}

func (c *MarkdownEditor) cutSelection() {
	if s := c.ed.SelectedText(); s != "" {
		c.clip().WriteText(s)
		c.edit(c.ed.Backspace)
	}
}

func (c *MarkdownEditor) paste() {
	c.clip().ReadText(func(s string) {
		if s == "" || c.ReadOnly || c.ed == nil {
			return
		}
		c.edit(func() bool { return c.ed.Insert(s) })
	})
}

// ---- layout measurements ------------------------------------------------------

// cell returns the width of one character cell of body text in px, measured
// from the probe element.
func (c *MarkdownEditor) cell() float64 {
	r, ok, err := c.Probe.Rect()
	if err != nil || !ok || r.W <= 0 {
		return mdDefaultCell
	}
	return r.W / 10
}

// lineScale and linePad are what a line's kind does to its character cells.
func lineScale(l markdown.Line) float64 {
	if l.Kind == markdown.Heading {
		return mdHeadingScale[l.Level]
	}
	return 1
}

func linePad(l markdown.Line) float64 {
	switch {
	case l.Kind == markdown.FenceOpen, l.Kind == markdown.FenceClose, l.Kind == markdown.CodeLine, l.Table&markdown.TableRow != 0:
		return mdFlatPad
	}
	return 0
}

// colsOf is how many cells a row of line l holds in a box width wide.
func colsOf(l markdown.Line, cell, width float64) int {
	n := int((width-2*linePad(l))/(cell*lineScale(l)) + 1e-6)
	return max(n, 1)
}

// lineAtOffset finds the index of the line that contains byte offset pos.
func (c *MarkdownEditor) lineAtOffset(pos int) int {
	lo, hi := 0, len(c.lines)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if c.lines[mid].Start <= pos {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// wrapper reports, for the vertical motions, how the lines wrap on screen.
func (c *MarkdownEditor) wrapper() markdown.Wrap {
	r, ok, err := c.Content.Rect()
	if err != nil || !ok {
		return nil
	}
	cell := c.cell()
	return func(ls int, _ string) int {
		return colsOf(c.lines[c.lineAtOffset(ls)], cell, r.W)
	}
}

// offsetAt returns the text offset under a pointer event that was delivered
// to a row. The text is laid out in character cells, wrapped anywhere, so
// the column and row follow from the row's box.
func (c *MarkdownEditor) offsetAt(line int, e *oneui.Event) int {
	l := c.lines[line]
	r, ok, err := c.Context().Rect(e.CurrentTarget)
	if err != nil || !ok {
		return l.End
	}
	text := c.ed.Text()[l.Start:l.End]
	cell := c.cell() * lineScale(l)
	pad := linePad(l)
	starts := mdtext.RowStarts(text, colsOf(l, c.cell(), r.W))
	rowH := r.H / float64(len(starts))
	row := min(max(int((e.ClientY-r.Y)/rowH), 0), len(starts)-1)
	x := math.Max(e.ClientX-r.X-pad, 0)
	from, to := starts[row], len(text)
	if row+1 < len(starts) {
		to = starts[row+1]
	}
	used := 0.0
	i := from
	for i < to {
		rn, n := utf8.DecodeRuneInString(text[i:])
		w := float64(mdtext.Cells(rn)) * cell
		if x < used+w/2 {
			break
		}
		used += w
		i += n
	}
	if row+1 < len(starts) && i >= to { // not onto the next row's start
		_, n := utf8.DecodeLastRuneInString(text[:to])
		i = to - n
	}
	return l.Start + i
}

// ---- pointer ------------------------------------------------------------------

// rowDown handles a primary-button press on a row: it places the caret, or
// extends the selection with Shift, or selects a word or a line on a double
// or triple press.
func (c *MarkdownEditor) rowDown(key int, e *oneui.Event) {
	c.ensure()
	e.PreventDefault() // keep focus where it is and start no document selection
	e.StopPropagation()
	line, ok := c.keyLine[key]
	if e.Button != 0 || !ok {
		return
	}
	off := c.offsetAt(line, e)
	now := c.now()
	if now.Sub(c.pressAt) < mdMultiClick && off == c.pressOff {
		c.pressN++
	} else {
		c.pressN = 1
	}
	c.pressAt, c.pressOff = now, off
	switch {
	case c.pressN == 2:
		c.ed.SelectWord(off)
	case c.pressN >= 3:
		c.ed.SelectLine(off)
	case e.Modifiers&changeset.ModShift != 0:
		c.ed.SetSelection(c.ed.Selection().Anchor, off)
	default:
		c.ed.SetSelection(off, off)
	}
	c.Focus()
	c.changed(false)
}

// rowMove extends the selection while the primary button is held.
func (c *MarkdownEditor) rowMove(key int, e *oneui.Event) {
	if e.Buttons&1 == 0 || c.ed == nil || c.pressN > 1 {
		return
	}
	line, ok := c.keyLine[key]
	if !ok {
		return
	}
	c.ed.SetSelection(c.ed.Selection().Anchor, c.offsetAt(line, e))
	c.changed(true)
}

// bodyDown handles a press on the empty area below the text: the caret goes
// to the end of the document.
func (c *MarkdownEditor) bodyDown(e *oneui.Event) {
	c.ensure()
	if e.Target != c.Content.Node() || e.Button != 0 || c.rendered() {
		return
	}
	e.PreventDefault()
	c.ed.SetSelection(len(c.ed.Text()), len(c.ed.Text()))
	c.Focus()
	c.changed(true)
}

// stopMouse keeps a press on a button from moving the caret or the focus.
func (c *MarkdownEditor) stopMouse(e *oneui.Event) {
	e.PreventDefault()
	e.StopPropagation()
}

// ---- headings, code blocks and tables -----------------------------------------

// toggle folds or unfolds the section under a heading.
func (c *MarkdownEditor) toggle(key int, e *oneui.Event) {
	c.stopMouse(e)
	line, ok := c.keyLine[key]
	if !ok {
		return
	}
	if c.collapsed[line] {
		delete(c.collapsed, line)
	} else {
		c.collapsed[line] = true
		// A caret inside the folded section would be out of sight.
		hidden := markdown.Hidden(c.lines, c.collapsed)
		if at := c.lineAtOffset(c.ed.Selection().Focus); hidden[at] {
			c.ed.SetSelection(c.lines[line].End, c.lines[line].End)
		}
	}
	c.changed(false)
}

// copyCode copies the body of a fenced code block and shows "Copied" for a
// moment.
func (c *MarkdownEditor) copyCode(key int, e *oneui.Event) {
	c.stopMouse(e)
	line, ok := c.keyLine[key]
	if !ok {
		return
	}
	c.clip().WriteText(markdown.FenceBody(c.ed.Text(), c.lines, line))
	c.copied[key] = true
	if c.copiedT != nil {
		c.copiedT.Stop()
	}
	if t, err := c.SetTimeout(1200*time.Millisecond, func() {
		clear(c.copied)
		c.changed(false)
	}); err == nil {
		c.copiedT = t
	}
	c.changed(false)
}

// openPreview shows the table that starts at a row as an HTML table.
func (c *MarkdownEditor) openPreview(key int, e *oneui.Event) {
	c.stopMouse(e)
	line, ok := c.keyLine[key]
	if !ok {
		return
	}
	var rows []string
	text := c.ed.Text()
	for i := line; i < len(c.lines) && c.lines[i].Table&markdown.TableRow != 0; i++ {
		rows = append(rows, text[c.lines[i].Start:c.lines[i].End])
		if c.lines[i].Table&markdown.TableLast != 0 {
			break
		}
	}
	t := markdown.ParseTable(rows)
	c.modal = &t
	c.changed(false)
	// Keys go to the focused element, so the preview takes the focus to see
	// its own Escape.
	c.after(func() { _ = c.Panel.Focus() })
}

// CloseModal closes the table preview.
func (c *MarkdownEditor) CloseModal() {
	c.modal = nil
	c.changed(false)
	c.Focus()
}
