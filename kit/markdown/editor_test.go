package markdown

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// at returns an editor holding text with the caret at the "|" in it.
func at(t *testing.T, s string) *Editor {
	t.Helper()
	i := strings.IndexByte(s, '|')
	if i < 0 {
		t.Fatal("no caret in " + s)
	}
	e := NewEditor(s[:i] + s[i+1:])
	e.Now = func() time.Time { return time.Unix(0, 0) }
	e.SetSelection(i, i)
	return e
}

// state renders the editor with its selection: "|" for a caret, "[" "]" around a range.
func state(e *Editor) string {
	t, r := e.Text(), e.Selection()
	if r.Empty() {
		return t[:r.Focus] + "|" + t[r.Focus:]
	}
	return t[:r.Start()] + "[" + t[r.Start():r.End()] + "]" + t[r.End():]
}

func TestEnterContinuesBullet(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"- one|", "- one\n- |"},
		{"  * two|", "  * two\n  * |"},
		{"+ a|b", "+ a\n+ |b"},
		{"- |", "|"},   // empty bullet: marker removed
		{"  - |", "|"}, // and its indent
		{"-| x", ""},   // before the marker's space: not a bullet continuation
		{"- x\n- |\n- y", "- x\n|\n- y"},
	} {
		e := at(t, c.in)
		if got := e.Newline(); c.want == "" {
			if got {
				t.Errorf("%q: handled, want not", c.in)
			}
			continue
		}
		if s := state(e); s != c.want {
			t.Errorf("%q: got %q want %q", c.in, s, c.want)
		}
	}
	// Not a bullet: left to the caller.
	if at(t, "plain|").Newline() {
		t.Error("plain line handled")
	}
}

func TestBackspaceAfterBulletMarker(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"- |text", "|text"},
		{"  + |text", "|text"},
		{"- t|ext", "- |ext"}, // anywhere else it is an ordinary backspace
	} {
		e := at(t, c.in)
		e.Backspace()
		if s := state(e); s != c.want {
			t.Errorf("%q: got %q want %q", c.in, s, c.want)
		}
	}
	e := at(t, "a|\u00e9") // multi-byte rune before caret goes whole
	e.Move(Right, false)
	e.Backspace()
	if state(e) != "a|" {
		t.Errorf("rune backspace: %q", state(e))
	}
}

func TestTabIndentOutdent(t *testing.T) {
	e := at(t, "a\nb|c")
	e.Indent()
	if s := state(e); s != "a\n  b|c" {
		t.Errorf("indent: %q", s)
	}
	e.Outdent()
	if s := state(e); s != "a\nb|c" {
		t.Errorf("outdent: %q", s)
	}
	if e.Outdent() {
		t.Error("outdent of an unindented line changed text")
	}
	e = at(t, " |x") // one space is not an indent unit
	if e.Outdent() {
		t.Error("one space outdented")
	}
}

func TestMoveLines(t *testing.T) {
	e := at(t, "a\nb|b\nc")
	if !e.MoveLines(true) || state(e) != "b|b\na\nc" {
		t.Errorf("up: %q", state(e))
	}
	if e.MoveLines(true) {
		t.Error("moved past the top")
	}
	first, second := e.MoveLines(false), e.MoveLines(false)
	if !first || !second || state(e) != "a\nc\nb|b" {
		t.Errorf("down: %q", state(e))
	}
	if e.MoveLines(false) {
		t.Error("moved past the bottom")
	}
	// A partly selected pair of lines moves whole; the selection follows.
	e = NewEditor("x\nabc\ndef\ny")
	e.SetSelection(3, 7) // "bc\nd"
	e.MoveLines(false)
	if e.Text() != "x\ny\nabc\ndef" || e.SelectedText() != "bc\nd" {
		t.Errorf("block down: %q sel %q", e.Text(), e.SelectedText())
	}
	// A selection that ends at the start of a line leaves that line behind.
	e = NewEditor("a\nb\nc")
	e.SetSelection(0, 2) // "a\n"
	e.MoveLines(false)
	if e.Text() != "b\na\nc" {
		t.Errorf("trailing line dragged along: %q", e.Text())
	}
	// Undo takes the move back in one step.
	e.Undo()
	if e.Text() != "a\nb\nc" {
		t.Errorf("undo: %q", e.Text())
	}
	if NewEditor("one line").MoveLines(true) {
		t.Error("single line moved")
	}
}

func TestShiftEnterAndInsertNewlines(t *testing.T) {
	e := at(t, "- a|")
	e.Insert("\n") // Shift+Enter: one plain newline even on a bullet
	if state(e) != "- a\n|" {
		t.Errorf("%q", state(e))
	}
	e.Insert("x\r\ny\rz")
	if e.Text() != "- a\nx\ny\nz" {
		t.Errorf("newlines not normalised: %q", e.Text())
	}
}

func TestAutoCloseComment(t *testing.T) {
	e := at(t, "a|")
	e.Insert(">")
	if state(e) != "a>|" {
		t.Fatalf("one > : %q", state(e))
	}
	e.Insert(">")
	if state(e) != "a>>|<<" || !e.AutoClosePending() {
		t.Fatalf("two > : %q", state(e))
	}
	// Escape right after takes the << out.
	if !e.CancelAutoClose() || state(e) != "a>>|" {
		t.Errorf("cancel: %q", state(e))
	}
	// Typing after the auto-close ends it.
	e = at(t, "|")
	e.Insert(">")
	e.Insert(">")
	e.Insert("x")
	if e.CancelAutoClose() || state(e) != ">>x|<<" {
		t.Errorf("typed through: %q", state(e))
	}
	// One undo takes back the whole typed ">>".
	e = at(t, "|")
	e.Insert(">")
	e.Insert(">")
	e.Undo()
	if e.Text() != "" {
		t.Errorf("undo of >>: %q", e.Text())
	}
}

func TestUndoRedoGroups(t *testing.T) {
	clock := time.Unix(100, 0)
	e := NewEditor("")
	e.Now = func() time.Time { return clock }
	for _, r := range "hello" {
		e.Insert(string(r))
		clock = clock.Add(100 * time.Millisecond)
	}
	if !e.CanUndo() || e.CanRedo() {
		t.Fatal("state")
	}
	// A pause longer than a second starts a new step.
	clock = clock.Add(2 * time.Second)
	for _, r := range " world" {
		e.Insert(string(r))
		clock = clock.Add(50 * time.Millisecond)
	}
	e.Undo()
	if e.Text() != "hello" {
		t.Errorf("first undo: %q", e.Text())
	}
	e.Undo()
	if e.Text() != "" || e.CanUndo() {
		t.Errorf("second undo: %q", e.Text())
	}
	e.Redo()
	e.Redo()
	if e.Text() != "hello world" || e.CanRedo() {
		t.Errorf("redo: %q", e.Text())
	}
	// A new edit clears the redo stack.
	e.Undo()
	e.Insert("!")
	if e.CanRedo() {
		t.Error("redo survived an edit")
	}
	// Redo restores the selection the edit left; undo the one before it.
	e = at(t, "ab|cd")
	e.SetSelection(1, 3)
	e.Insert("X")
	if state(e) != "aX|d" {
		t.Fatalf("%q", state(e))
	}
	e.Undo()
	if state(e) != "a[bc]d" {
		t.Errorf("undo selection: %q", state(e))
	}
	e.Redo()
	if state(e) != "aX|d" {
		t.Errorf("redo selection: %q", state(e))
	}
}

func TestBackspaceRunIsOneStep(t *testing.T) {
	clock := time.Unix(0, 0)
	e := NewEditor("abcdef")
	e.Now = func() time.Time { return clock }
	for range 3 {
		e.Backspace()
		clock = clock.Add(10 * time.Millisecond)
	}
	if e.Text() != "abc" {
		t.Fatal(e.Text())
	}
	e.Undo()
	if e.Text() != "abcdef" {
		t.Errorf("one undo should restore the burst: %q", e.Text())
	}
	e.SetSelection(0, 0)
	for range 2 {
		e.Delete()
	}
	if e.Text() != "cdef" {
		t.Fatal(e.Text())
	}
	e.Undo()
	if e.Text() != "abcdef" {
		t.Errorf("forward delete burst: %q", e.Text())
	}
}

func TestUndoLimit(t *testing.T) {
	e := NewEditor("")
	e.MaxUndo = 3
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		e.Newline()
		e.InsertAt(0, s) // each is its own step
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != 3 {
		t.Errorf("undo steps = %d, want 3", n)
	}
}

func TestSelectionCommands(t *testing.T) {
	e := NewEditor("foo bar_baz  qux\nnext")
	e.SelectWord(5)
	if e.SelectedText() != "bar_baz" {
		t.Errorf("word: %q", e.SelectedText())
	}
	e.SelectWord(11)
	if e.SelectedText() != "  " {
		t.Errorf("space run: %q", e.SelectedText())
	}
	e.SelectLine(2)
	if e.SelectedText() != "foo bar_baz  qux" {
		t.Errorf("line: %q", e.SelectedText())
	}
	e.SelectAll()
	if e.SelectedText() != e.Text() {
		t.Error("select all")
	}
	e.Move(Left, false)
	if state(e)[0] != '|' {
		t.Errorf("left collapses to start: %q", state(e))
	}
	e.Move(WordRight, false)
	e.Move(WordRight, true)
	if e.SelectedText() != " bar_baz" {
		t.Errorf("shift+ctrl+right: %q", e.SelectedText())
	}
	e.Move(DocEnd, true)
	e.Move(WordLeft, true)
	if !strings.HasSuffix(e.Text(), e.Text()[e.Selection().Focus:]) || e.Selection().Anchor != 3 {
		t.Errorf("anchor moved: %+v", e.Selection())
	}
}

func TestOffsetsStayOnRuneBoundaries(t *testing.T) {
	e := NewEditor("a\u00e9\u4e16z")
	e.SetSelection(2, 3) // inside é and 世
	r := e.Selection()
	for _, off := range []int{r.Anchor, r.Focus} {
		if off != 1 && off != 3 {
			t.Errorf("offset %d not on a boundary", off)
		}
	}
	e.SetSelection(-5, 999)
	if r := e.Selection(); r.Anchor != 0 || r.Focus != len(e.Text()) {
		t.Errorf("clamp: %+v", r)
	}
	e.Reset("bad\xffbytes\r\nx")
	if e.Text() != "bad\uFFFDbytes\nx" {
		t.Errorf("normalise: %q", e.Text())
	}
}

func TestVerticalMotion(t *testing.T) {
	e := NewEditor("abcdef\nxy\nghijkl")
	e.SetSelection(5, 5)
	e.MoveVertical(1, nil, false)
	if e.Selection().Focus != 9 { // end of "xy"
		t.Errorf("down onto a short line: %d", e.Selection().Focus)
	}
	e.MoveVertical(1, nil, false)
	if e.Selection().Focus != 10+5 { // the remembered column
		t.Errorf("column kept: %d", e.Selection().Focus)
	}
	e.MoveVertical(1, nil, false)
	if e.Selection().Focus != len(e.Text()) {
		t.Errorf("down from the last row goes to the end: %d", e.Selection().Focus)
	}
	e.MoveVertical(-3, nil, false)
	if e.Selection().Focus != 0 {
		t.Errorf("up past the top: %d", e.Selection().Focus)
	}
	// Wrapped rows count as rows.
	w := func(int, string) int { return 4 }
	e = NewEditor("abcdefghij\nz")
	e.SetSelection(1, 1)
	e.MoveVertical(1, w, false)
	if e.Selection().Focus != 5 {
		t.Errorf("wrapped down: %d", e.Selection().Focus)
	}
	e.MoveVertical(2, w, false)    // row 3 of the line is "ij", then line 2
	if e.Selection().Focus != 12 { // "z" is one cell wide: the column clamps to its end
		t.Errorf("wrapped to next line: %d", e.Selection().Focus)
	}
	e.MoveVertical(-1, w, true)
	if e.Selection().Anchor != 12 {
		t.Errorf("extend keeps the anchor: %+v", e.Selection())
	}
}

func TestDeleteWord(t *testing.T) {
	e := at(t, "one two|")
	e.DeleteWord(true)
	if state(e) != "one |" {
		t.Errorf("%q", state(e))
	}
	e.DeleteWord(true)
	if state(e) != "|" {
		t.Errorf("%q", state(e))
	}
	e = at(t, "|one two")
	e.DeleteWord(false)
	if state(e) != "| two" {
		t.Errorf("%q", state(e))
	}
}

func TestSizeLimit(t *testing.T) {
	e := NewEditor(strings.Repeat("a", MaxTextBytes))
	if e.Insert("b") || len(e.Text()) != MaxTextBytes {
		t.Error("grew past MaxTextBytes")
	}
	e.Reset(strings.Repeat("\u4e16", MaxTextBytes))
	if len(e.Text()) > MaxTextBytes {
		t.Error("Reset kept too much")
	}
}

func FuzzEditor(f *testing.F) {
	f.Add("- a\n  - b\n```\nx\n```", uint64(0x0102030405060708))
	f.Fuzz(func(t *testing.T, doc string, ops uint64) {
		e := NewEditor(doc)
		for i := 0; i < 16; i++ {
			switch ops >> (4 * i) & 15 {
			case 0:
				e.Insert("é>")
			case 1:
				e.Newline()
			case 2:
				e.Backspace()
			case 3:
				e.Delete()
			case 4:
				e.Indent()
			case 5:
				e.Outdent()
			case 6:
				e.MoveLines(i%2 == 0)
			case 7:
				e.Undo()
			case 8:
				e.Redo()
			case 9:
				e.Move(Motion(i%8), i%3 == 0)
			case 10:
				e.MoveVertical(i%5-2, func(int, string) int { return 3 }, false)
			case 11:
				e.SetSelection(i*3, i*5)
			case 12:
				e.SelectWord(i * 2)
			case 13:
				e.DeleteWord(i%2 == 0)
			case 14:
				e.CancelAutoClose()
			default:
				e.InsertAt(i, "\r\n")
			}
			r := e.Selection()
			if r.Anchor < 0 || r.Focus > len(e.Text()) || r.Anchor > len(e.Text()) || r.Focus < 0 {
				t.Fatalf("selection %+v out of %d", r, len(e.Text()))
			}
			if !utf8.ValidString(e.Text()) {
				t.Fatalf("invalid UTF-8 after op %d", i)
			}
		}
		for e.Undo() {
		}
		if e.Text() != Normalize(doc) {
			t.Fatalf("undo all: %q != %q", e.Text(), Normalize(doc))
		}
	})
}
