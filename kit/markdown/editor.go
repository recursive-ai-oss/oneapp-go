package markdown

import (
	"recursiveai.org/go/oneapp/internal/mdtext"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxTextBytes is the largest document an Editor accepts. An edit that would
// grow the text past it is refused (and reports no change); Reset truncates.
const MaxTextBytes = 32 << 20

// DefaultMaxUndo is the number of undo steps an Editor keeps unless MaxUndo is
// set; older steps are dropped.
const DefaultMaxUndo = 100

// typingGap is how long a pause ends a run of typing, so one undo step takes
// back a burst of typing and not a whole session.
const typingGap = time.Second

// Range is a selection: Anchor is where it began and Focus is the caret end,
// so Focus < Anchor is a selection made backwards. Both are byte offsets.
// Anchor and Focus are the byte offsets where the selection began and ends
// now; equal offsets are a caret.
type Range struct{ Anchor, Focus int }

// Start returns the lower end.
func (r Range) Start() int { return min(r.Anchor, r.Focus) }

// End returns the higher end.
func (r Range) End() int { return max(r.Anchor, r.Focus) }

// Empty reports whether the range is a caret.
func (r Range) Empty() bool { return r.Anchor == r.Focus }

type editKind uint8

const (
	kNone editKind = iota
	kType
	kBack
	kForward
)

type entry struct {
	at       int
	old, new string
	before   Range
	after    Range
	kind     editKind
	when     time.Time
}

// Editor is a text buffer with a selection and an undo history. The commands
// are the ones a keyboard drives; the editor owns no keys or layout, so a
// window, a test or a script drives it alike. The zero value is not usable;
// call [NewEditor]. An Editor is not safe for concurrent use.
type Editor struct {
	// MaxUndo is the number of undo steps kept; 0 means [DefaultMaxUndo].
	MaxUndo int
	// Now supplies the time that decides whether typing continues an undo
	// step; nil means time.Now.
	Now func() time.Time

	text  string
	sel   Range
	undo  []entry
	redo  []entry
	bytes int // size of the undo and redo entries

	autoClose int // offset of an auto-inserted "<<", or -1
	goal      int // remembered column, in cells, of vertical moves; -1 none
}

// NewEditor returns an editor holding text, with the caret at its end.
func NewEditor(text string) *Editor {
	e := &Editor{}
	e.Reset(text)
	return e
}

func (e *Editor) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Normalize returns text as the editor stores it: valid UTF-8, with every
// line break a single "\n".
func Normalize(text string) string {
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\uFFFD")
	}
	if strings.IndexByte(text, '\r') >= 0 {
		text = strings.ReplaceAll(text, "\r\n", "\n")
		text = strings.ReplaceAll(text, "\r", "\n")
	}
	return text
}

// Reset replaces the document, clears the undo history and puts the caret at
// the end. Text longer than [MaxTextBytes] is cut at a rune boundary.
func (e *Editor) Reset(text string) {
	text = Normalize(text)
	if len(text) > MaxTextBytes {
		text = text[:MaxTextBytes]
		for len(text) > 0 && !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	e.text = text
	e.sel = Range{len(text), len(text)}
	e.undo, e.redo, e.bytes = nil, nil, 0
	e.autoClose, e.goal = -1, -1
}

// Text returns the document.
func (e *Editor) Text() string { return e.text }

// Selection returns the selection.
func (e *Editor) Selection() Range { return e.sel }

// SelectedText returns the selected text.
func (e *Editor) SelectedText() string { return e.text[e.sel.Start():e.sel.End()] }

// snap clamps an offset into the text and moves it back to a rune boundary.
func (e *Editor) snap(i int) int {
	i = max(0, min(i, len(e.text)))
	for i > 0 && i < len(e.text) && !utf8.RuneStart(e.text[i]) {
		i--
	}
	return i
}

// SetSelection selects from anchor to focus; offsets are clamped to the text
// and moved to rune boundaries. It ends a pending ">>" auto-close.
func (e *Editor) SetSelection(anchor, focus int) {
	e.sel = Range{e.snap(anchor), e.snap(focus)}
	e.autoClose, e.goal = -1, -1
}

// SelectAll selects the whole document.
func (e *Editor) SelectAll() { e.SetSelection(0, len(e.text)) }

// LineStart returns the offset where the line containing pos begins.
func (e *Editor) LineStart(pos int) int {
	pos = e.snap(pos)
	return strings.LastIndexByte(e.text[:pos], '\n') + 1
}

// LineEnd returns the offset of the newline that ends the line containing
// pos, or the length of the text.
func (e *Editor) LineEnd(pos int) int {
	pos = e.snap(pos)
	if i := strings.IndexByte(e.text[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(e.text)
}

// SelectWord selects the word, or the run of space or punctuation, at pos.
func (e *Editor) SelectWord(pos int) {
	pos = e.snap(pos)
	a, b := pos, pos
	if pos < len(e.text) {
		cl := classAt(e.text, pos)
		for a > 0 {
			r, n := utf8.DecodeLastRuneInString(e.text[:a])
			if classOf(r) != cl {
				break
			}
			a -= n
		}
		for b < len(e.text) {
			r, n := utf8.DecodeRuneInString(e.text[b:])
			if classOf(r) != cl || r == '\n' {
				break
			}
			b += n
		}
		if b == a {
			b += utf8.RuneLen(rune(e.text[a]))
		}
	}
	e.SetSelection(a, b)
}

// SelectLine selects the line containing pos, without its newline.
func (e *Editor) SelectLine(pos int) { e.SetSelection(e.LineStart(pos), e.LineEnd(pos)) }

// ---- the edit primitive and undo ----------------------------------------------

// replace swaps text[a:b] for s, records the step and sets the selection to
// after. It reports whether the text changed.
func (e *Editor) replace(a, b int, s string, kind editKind, after int) bool {
	old := e.text[a:b]
	if old == s {
		e.sel = Range{after, after}
		return false
	}
	if len(e.text)-len(old)+len(s) > MaxTextBytes {
		return false
	}
	before := e.sel
	e.text = e.text[:a] + s + e.text[b:]
	e.sel = Range{after, after}
	e.autoClose, e.goal = -1, -1
	e.record(entry{at: a, old: old, new: s, before: before, after: e.sel, kind: kind, when: e.now()})
	return true
}

func (e *Editor) record(n entry) {
	e.clearRedo()
	if k := len(e.undo); k > 0 && n.kind != kNone {
		top := &e.undo[k-1]
		if top.kind == n.kind && n.when.Sub(top.when) < typingGap && n.when.Sub(top.when) >= 0 {
			merged := false
			switch n.kind {
			case kType:
				if n.old == "" && n.at == top.at+len(top.new) {
					top.new += n.new
					merged = true
				}
			case kBack:
				if top.new == "" && n.new == "" && n.at+len(n.old) == top.at {
					top.at, top.old = n.at, n.old+top.old
					merged = true
				}
			case kForward:
				if top.new == "" && n.new == "" && n.at == top.at {
					top.old += n.old
					merged = true
				}
			}
			if merged {
				e.bytes += len(n.old) + len(n.new)
				top.after, top.when = n.after, n.when
				return
			}
		}
	}
	e.undo = append(e.undo, n)
	e.bytes += len(n.old) + len(n.new)
	limit := e.MaxUndo
	if limit <= 0 {
		limit = DefaultMaxUndo
	}
	for len(e.undo) > limit || e.bytes > 4*MaxTextBytes && len(e.undo) > 1 {
		e.bytes -= len(e.undo[0].old) + len(e.undo[0].new)
		e.undo = e.undo[1:]
	}
}

func (e *Editor) clearRedo() {
	for _, n := range e.redo {
		e.bytes -= len(n.old) + len(n.new)
	}
	e.redo = nil
}

// CanUndo reports whether there is an edit to take back.
func (e *Editor) CanUndo() bool { return len(e.undo) > 0 }

// CanRedo reports whether there is an undone edit to bring back.
func (e *Editor) CanRedo() bool { return len(e.redo) > 0 }

// Undo takes back the last edit, or the burst of typing it belongs to, and
// restores the selection from before it. It reports whether it did anything.
func (e *Editor) Undo() bool {
	k := len(e.undo)
	if k == 0 {
		return false
	}
	n := e.undo[k-1]
	e.undo = e.undo[:k-1]
	e.text = e.text[:n.at] + n.old + e.text[n.at+len(n.new):]
	e.sel = n.before
	e.redo = append(e.redo, n)
	e.autoClose, e.goal = -1, -1
	return true
}

// Redo brings back the edit Undo took back and selects what it left selected.
func (e *Editor) Redo() bool {
	k := len(e.redo)
	if k == 0 {
		return false
	}
	n := e.redo[k-1]
	e.redo = e.redo[:k-1]
	e.text = e.text[:n.at] + n.new + e.text[n.at+len(n.old):]
	e.sel = n.after
	e.undo = append(e.undo, n)
	// A redone step must not absorb later typing.
	e.undo[len(e.undo)-1].kind = kNone
	e.autoClose, e.goal = -1, -1
	return true
}

// ---- editing commands ---------------------------------------------------------

// Insert replaces the selection with s, as typing or pasting does. Line breaks
// in s are normalised. Typing one character continues the current undo step
// while the typing is contiguous and under a second apart. Typing ">" right
// after a ">" also inserts "<<" after the caret, to close an inline comment;
// [Editor.CancelAutoClose] takes it out again. It reports whether the text
// changed.
func (e *Editor) Insert(s string) bool {
	s = Normalize(s)
	if s == "" && e.sel.Empty() {
		return false
	}
	a, b := e.sel.Start(), e.sel.End()
	kind := kNone
	if utf8.RuneCountInString(s) == 1 {
		kind = kType
	}
	if s == ">" && a == b && a > 0 && e.text[a-1] == '>' {
		if !e.replace(a, b, ">", kind, a+1) {
			return false
		}
		// The auto-closing "<<" joins the same undo step.
		at := a + 1
		old := e.sel
		e.text = e.text[:at] + "<<" + e.text[at:]
		if k := len(e.undo); k > 0 {
			e.undo[k-1].new += "<<"
			e.bytes += 2
		}
		e.sel = old
		e.autoClose = at
		return true
	}
	return e.replace(a, b, s, kind, a+len(s))
}

// InsertAt inserts s at offset pos (clamped), keeps the undo history and puts
// the caret after it.
func (e *Editor) InsertAt(pos int, s string) bool {
	s = Normalize(s)
	if s == "" {
		return false
	}
	pos = e.snap(pos)
	return e.replace(pos, pos, s, kNone, pos+len(s))
}

// CancelAutoClose removes the "<<" that typing ">>" inserted, when the caret
// is still where it was inserted and nothing else has been edited. It reports
// whether it did.
func (e *Editor) CancelAutoClose() bool {
	at := e.autoClose
	if at < 0 || !e.sel.Empty() || e.sel.Focus != at || !strings.HasPrefix(e.text[at:], "<<") {
		return false
	}
	// Take the "<<" out of the step that inserted it, so one Undo still
	// takes back the whole typed ">>".
	e.text = e.text[:at] + e.text[at+2:]
	if k := len(e.undo); k > 0 && strings.HasSuffix(e.undo[k-1].new, "<<") {
		e.undo[k-1].new = strings.TrimSuffix(e.undo[k-1].new, "<<")
		e.bytes -= 2
	}
	e.autoClose = -1
	return true
}

// AutoClosePending reports whether a ">>" just inserted its "<<" and
// CancelAutoClose would remove it.
func (e *Editor) AutoClosePending() bool {
	return e.autoClose >= 0 && e.sel.Empty() && e.sel.Focus == e.autoClose
}

// Newline handles Enter. On a bullet line ("- ", "* " or "+ " after any
// indent) with the caret after the marker it continues the list with the same
// indent and marker; on a bullet line with no text it takes the marker off.
// It reports false, having done nothing, where Enter has no list meaning; the
// caller then inserts "\n".
func (e *Editor) Newline() bool {
	pos := e.sel.Start()
	ls, le := e.LineStart(pos), e.LineEnd(pos)
	indent, marker, ok := bulletPrefix(e.text[ls:le])
	if !ok {
		return false
	}
	prefix := len(indent) + len(marker)
	col := pos - ls
	if col < prefix {
		return false
	}
	if strings.TrimSpace(e.text[ls+prefix:le]) == "" && col == prefix {
		e.replace(ls, ls+prefix, "", kNone, ls)
		return true
	}
	e.replace(pos, e.sel.End(), "\n"+indent+marker, kNone, pos+1+prefix)
	return true
}

// Backspace deletes the selection, or with a caret the character before it. On
// a bullet line, with the caret right after the marker, it takes the marker
// and indent off and keeps the text. It reports whether the text changed.
func (e *Editor) Backspace() bool {
	if !e.sel.Empty() {
		return e.replace(e.sel.Start(), e.sel.End(), "", kNone, e.sel.Start())
	}
	pos := e.sel.Focus
	ls, le := e.LineStart(pos), e.LineEnd(pos)
	if indent, marker, ok := bulletPrefix(e.text[ls:le]); ok && pos-ls == len(indent)+len(marker) {
		return e.replace(ls, pos, "", kNone, ls)
	}
	if pos == 0 {
		return false
	}
	_, n := utf8.DecodeLastRuneInString(e.text[:pos])
	return e.replace(pos-n, pos, "", kBack, pos-n)
}

// Delete deletes the selection, or with a caret the character after it.
func (e *Editor) Delete() bool {
	if !e.sel.Empty() {
		return e.replace(e.sel.Start(), e.sel.End(), "", kNone, e.sel.Start())
	}
	pos := e.sel.Focus
	if pos >= len(e.text) {
		return false
	}
	_, n := utf8.DecodeRuneInString(e.text[pos:])
	return e.replace(pos, pos+n, "", kForward, pos)
}

// DeleteWord deletes the selection, or back (or forward) to the word boundary
// a Ctrl+Backspace (Ctrl+Delete) reaches.
func (e *Editor) DeleteWord(back bool) bool {
	if !e.sel.Empty() {
		return e.replace(e.sel.Start(), e.sel.End(), "", kNone, e.sel.Start())
	}
	pos := e.sel.Focus
	to := e.wordBoundary(pos, back)
	if to == pos {
		return false
	}
	a, b := min(pos, to), max(pos, to)
	return e.replace(a, b, "", kNone, a)
}

// Indent puts two spaces at the start of the caret's line and moves the caret
// with them; the selection collapses to the caret.
func (e *Editor) Indent() bool {
	pos := e.sel.Start()
	ls := e.LineStart(pos)
	return e.replace(ls, ls, "  ", kNone, pos+2)
}

// Outdent takes two leading spaces off the caret's line, if it has them.
func (e *Editor) Outdent() bool {
	pos := e.sel.Start()
	ls := e.LineStart(pos)
	if !strings.HasPrefix(e.text[ls:], "  ") {
		return false
	}
	return e.replace(ls, ls+2, "", kNone, max(ls, pos-2))
}

// MoveLines moves the lines the selection touches one line up or down; whole
// lines move even when partly selected, and a selection ending at the very
// start of a line leaves that line behind. The selection follows the text. It
// reports false at the top or bottom of the document.
func (e *Editor) MoveLines(up bool) bool {
	lines := strings.Split(e.text, "\n")
	if len(lines) < 2 {
		return false
	}
	locate := func(pos int) (line, col int) {
		start := 0
		for i, l := range lines {
			if pos <= start+len(l) {
				return i, pos - start
			}
			start += len(l) + 1
		}
		return len(lines) - 1, len(lines[len(lines)-1])
	}
	sl, sc := locate(e.sel.Start())
	el, ec := locate(e.sel.End())
	first, last := sl, el
	if last > first && ec == 0 {
		last--
	}
	if up && first == 0 || !up && last == len(lines)-1 {
		return false
	}
	var nl []string
	var nf, nlast int
	if up {
		nl = append(nl, lines[:first-1]...)
		nl = append(nl, lines[first:last+1]...)
		nl = append(nl, lines[first-1])
		nl = append(nl, lines[last+1:]...)
		nf, nlast = first-1, last-1
	} else {
		nl = append(nl, lines[:first]...)
		nl = append(nl, lines[last+1])
		nl = append(nl, lines[first:last+1]...)
		nl = append(nl, lines[last+2:]...)
		nf, nlast = first+1, last+1
	}
	offsetOf := func(line, col int) int {
		if line >= len(nl) {
			return len(e.text) // the line after the block does not exist: the end
		}
		off := 0
		for i := 0; i < line; i++ {
			off += len(nl[i]) + 1
		}
		c := min(col, len(nl[line]))
		for c > 0 && c < len(nl[line]) && !utf8.RuneStart(nl[line][c]) {
			c--
		}
		return off + c
	}
	ns := offsetOf(nf, sc)
	ne := offsetOf(nlast, ec)
	if el > sl && ec == 0 {
		ne = offsetOf(nlast+1, 0)
	}
	// One edit covering the changed lines keeps the step small.
	lo := min(first, nf)
	hi := max(last, nlast)
	a := offsetIn(lines, lo)
	b := offsetIn(lines, hi+1) - 1
	newMid := strings.Join(nl[lo:hi+1], "\n")
	changed := e.replace(a, b, newMid, kNone, ns)
	// replace collapses the selection; restore the moved one.
	e.sel = Range{ns, ne}
	if k := len(e.undo); changed && k > 0 {
		e.undo[k-1].after = e.sel
	}
	return true
}

// offsetIn returns the offset of the start of line i of lines joined by "\n";
// i == len(lines) gives the length of the joined text plus one.
func offsetIn(lines []string, i int) int {
	off := 0
	for k := 0; k < i && k < len(lines); k++ {
		off += len(lines[k]) + 1
	}
	return off
}

// ---- motion -------------------------------------------------------------------

// Motion is a caret movement.
type Motion uint8

// The horizontal motions.
const (
	// Left moves one character left; with a selection and no extend it goes to the selection's start.
	Left Motion = iota
	// Right moves one character right.
	Right
	// WordLeft moves to the start of the previous word.
	WordLeft
	// WordRight moves to the end of the next word.
	WordRight
	// LineHome moves to the start of the line.
	LineHome
	// LineEndOf moves to the end of the line.
	LineEndOf
	// DocStart moves to the start of the document.
	DocStart
	// DocEnd moves to the end of the document.
	DocEnd
)

// Move moves the caret; with extend the selection grows from its anchor to the
// new caret, otherwise it collapses to it.
func (e *Editor) Move(m Motion, extend bool) {
	f := e.sel.Focus
	var to int
	switch m {
	case Left:
		if !extend && !e.sel.Empty() {
			to = e.sel.Start()
		} else if f > 0 {
			_, n := utf8.DecodeLastRuneInString(e.text[:f])
			to = f - n
		}
	case Right:
		if !extend && !e.sel.Empty() {
			to = e.sel.End()
		} else if f < len(e.text) {
			_, n := utf8.DecodeRuneInString(e.text[f:])
			to = f + n
		} else {
			to = f
		}
	case WordLeft:
		to = e.wordBoundary(f, true)
	case WordRight:
		to = e.wordBoundary(f, false)
	case LineHome:
		to = e.LineStart(f)
	case LineEndOf:
		to = e.LineEnd(f)
	case DocStart:
		to = 0
	case DocEnd:
		to = len(e.text)
	}
	e.moveTo(to, extend)
}

func (e *Editor) moveTo(to int, extend bool) {
	anchor := to
	if extend {
		anchor = e.sel.Anchor
	}
	goal := e.goal
	e.SetSelection(anchor, to)
	e.goal = goal
}

// Wrap tells the vertical motions how a line is wrapped: the number of cells
// a row of the line holds, where a character takes one cell or two (see
// [Cells]). It receives the offset of the start of the line and its text. A
// result of 0 or less means the line does not wrap.
type Wrap func(lineStart int, line string) int

// MoveVertical moves the caret by whole visual rows, down for a positive rows
// and up for a negative one, keeping its column the way an arrow key does
// (the column is remembered across short rows). At the first or last row it
// goes to the start or end of the document. With extend the selection grows.
func (e *Editor) MoveVertical(rows int, wrap Wrap, extend bool) {
	pos := e.sel.Focus
	goal := e.goal
	step := 1
	if rows < 0 {
		step, rows = -1, -rows
	}
	for ; rows > 0; rows-- {
		ls := e.LineStart(pos)
		le := e.LineEnd(pos)
		cols := 0
		if wrap != nil {
			cols = wrap(ls, e.text[ls:le])
		}
		starts := mdtext.RowStarts(e.text[ls:le], cols)
		row := 0
		for i, s := range starts {
			if ls+s <= pos {
				row = i
			}
		}
		if goal < 0 {
			goal = mdtext.CellsIn(e.text[ls+starts[row] : pos])
		}
		target := row + step
		var tls, tle, trow int
		var tstarts []int
		switch {
		case target >= 0 && target < len(starts):
			tls, tle, trow, tstarts = ls, le, target, starts
		case target < 0:
			if ls == 0 {
				e.moveTo(0, extend)
				e.goal = -1
				return
			}
			tls = e.LineStart(ls - 1)
			tle = ls - 1
			c := 0
			if wrap != nil {
				c = wrap(tls, e.text[tls:tle])
			}
			tstarts = mdtext.RowStarts(e.text[tls:tle], c)
			trow = len(tstarts) - 1
		default:
			if le >= len(e.text) {
				e.moveTo(len(e.text), extend)
				e.goal = -1
				return
			}
			tls = le + 1
			tle = e.LineEnd(tls)
			c := 0
			if wrap != nil {
				c = wrap(tls, e.text[tls:tle])
			}
			tstarts = mdtext.RowStarts(e.text[tls:tle], c)
			trow = 0
		}
		rs := tls + tstarts[trow]
		re := tle
		wrapped := trow+1 < len(tstarts)
		if wrapped {
			re = tls + tstarts[trow+1]
		}
		pos = rs
		used := 0
		for pos < re {
			r, n := utf8.DecodeRuneInString(e.text[pos:])
			w := mdtext.Cells(r)
			if used+w > goal {
				break
			}
			used += w
			if wrapped && pos+n >= re {
				break // not onto the boundary, which is the next row's start
			}
			pos += n
		}
	}
	e.moveTo(pos, extend)
	e.goal = goal
}

// wordBoundary returns where a word motion from pos lands.
func (e *Editor) wordBoundary(pos int, back bool) int {
	t := e.text
	if back {
		for pos > 0 {
			r, n := utf8.DecodeLastRuneInString(t[:pos])
			if r != '\n' && !unicode.IsSpace(r) {
				break
			}
			pos -= n
			if r == '\n' {
				return pos
			}
		}
		if pos == 0 {
			return 0
		}
		r, _ := utf8.DecodeLastRuneInString(t[:pos])
		cl := classOf(r)
		for pos > 0 {
			r, n := utf8.DecodeLastRuneInString(t[:pos])
			if classOf(r) != cl {
				break
			}
			pos -= n
		}
		return pos
	}
	for pos < len(t) {
		r, n := utf8.DecodeRuneInString(t[pos:])
		if r != '\n' && !unicode.IsSpace(r) {
			break
		}
		pos += n
		if r == '\n' {
			return pos
		}
	}
	if pos >= len(t) {
		return len(t)
	}
	r, _ := utf8.DecodeRuneInString(t[pos:])
	cl := classOf(r)
	for pos < len(t) {
		r, n := utf8.DecodeRuneInString(t[pos:])
		if classOf(r) != cl {
			break
		}
		pos += n
	}
	return pos
}

// character classes for word motions
const (
	clSpace = iota
	clWord
	clPunct
)

func classOf(r rune) int {
	switch {
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return clWord
	case unicode.IsSpace(r):
		return clSpace
	}
	return clPunct
}

func classAt(t string, i int) int {
	r, _ := utf8.DecodeRuneInString(t[i:])
	return classOf(r)
}
