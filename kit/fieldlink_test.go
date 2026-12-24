package kit

import (
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/dom"
)

// A row states the fact once: the Field's error marks the control it names.
func TestFieldMarksItsControl(t *testing.T) {
	doc := dom.New()
	ctx := oneui.New(doc)
	input, field := &Input{ID: "name"}, &Field{For: "name"}
	for _, c := range []oneui.Component{input, field} {
		if err := ctx.Mount(c); err != nil {
			t.Fatal(err)
		}
	}
	marked := func() bool {
		if err := ctx.Commit(); err != nil {
			t.Fatal(err)
		}
		n, _ := doc.Query(`input[aria-invalid="true"]`)
		return n != nil
	}
	if marked() {
		t.Fatal("marked without an error")
	}
	field.SetError("Required")
	if !marked() {
		t.Fatal("the Field's error did not reach the control")
	}
	field.SetError("")
	if marked() {
		t.Fatal("still marked after the error went")
	}
}
