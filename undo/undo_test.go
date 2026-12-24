package undo_test

import (
	"errors"
	"fmt"
	"testing"

	"recursiveai.org/go/oneapp/undo"
)

func ExampleHistory() {
	var items []string
	var h undo.History
	h.Apply(undo.Func("add line", func() { items = append(items, "milk") }, func() { items = items[:len(items)-1] }))
	h.Undo()
	fmt.Println(len(items), h.RedoLabel())
	// Output: 0 add line
}

func ExampleValue() {
	title := "Draft"
	var h undo.History
	set := func(s string) { title = s }
	h.Apply(undo.Value("rename", title, "Re", set, "title"))
	h.Apply(undo.Value("rename", title, "Report", set, "title"))
	h.Undo()
	fmt.Println(title)
	// Output: Draft
}

func ExampleHistory_Group() {
	n := 0
	var h undo.History
	paste := func() {
		defer h.Group("Paste")()
		for range 3 {
			h.Apply(undo.Func("add", func() { n++ }, func() { n-- }))
		}
	}
	paste()
	h.Undo()
	fmt.Println(n, h.RedoLabel())
	// Output: 0 Paste
}

func TestCleanIsLostWithTheOldestStep(t *testing.T) {
	var h undo.History
	h.SetLimit(1)
	nothing := func() {}
	h.Apply(undo.Func("a", nothing, nothing))
	h.Apply(undo.Func("b", nothing, nothing))
	h.Undo()
	if h.IsClean() {
		t.Fatal("clean although the start cannot be reached")
	}
}

type failing struct{}

func (failing) Label() string { return "f" }
func (failing) Redo() error   { return nil }
func (failing) Undo() error   { return errors.ErrUnsupported }

func TestAFailedStepStays(t *testing.T) {
	var h undo.History
	n := 0
	end := h.Group("g")
	h.Record(failing{})
	h.Apply(undo.Func("add", func() { n++ }, func() { n-- }))
	end()
	if ok, err := h.Undo(); ok || err == nil || n != 1 || !h.CanUndo() {
		t.Fatalf("ok=%v err=%v n=%d", ok, err, n)
	}
}
