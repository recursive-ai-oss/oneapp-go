package undo_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/undo"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

func ExampleChord() {
	for _, e := range []oneui.Event{
		{Key: "z", Modifiers: changeset.ModControl}, {Key: "Z", Modifiers: changeset.ModMeta | changeset.ModShift},
		{Key: "y", Modifiers: changeset.ModControl}, {Key: "y", Modifiers: changeset.ModMeta}, {Key: "z"},
	} {
		fmt.Println(undo.Chord(&e))
	}
	// Output:
	// false true
	// true true
	// true true
	// false false
	// false false
}
