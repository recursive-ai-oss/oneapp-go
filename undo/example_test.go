package undo_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/undo"
)

func Example() {
	title := "Draft"
	var h undo.History
	set := func(v string) { title = v }
	if err := h.Apply(undo.Value("Rename", title, "Final", set, "")); err != nil {
		fmt.Println(err)
	}
	fmt.Println(title, h.UndoLabel())
	if _, err := h.Undo(); err != nil {
		fmt.Println(err)
	}
	fmt.Println(title, h.CanRedo())
	// Output:
	// Final Rename
	// Draft true
}
