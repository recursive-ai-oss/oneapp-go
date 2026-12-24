package kit_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// mount mounts c in a fresh reference document and applies its first change set.
func mount(c oneui.Component) (*dom.Document, *oneui.Context) {
	doc := dom.New()
	ctx := oneui.New(doc)
	if err := ctx.Mount(c); err != nil {
		panic(err)
	}
	if err := ctx.Commit(); err != nil {
		panic(err)
	}
	return doc, ctx
}

// A Checkbox with OnToggle is controlled: it shows only what its
// parent passes, so the parent can refuse a change.
func ExampleCheckbox() {
	var requested []bool
	box := &kit.Checkbox{Label: "Accept terms", OnChange: func(v bool) {
		requested = append(requested, v)
	}}
	doc, ctx := mount(box)
	_ = doc.Click("button")
	_ = ctx.Commit()
	fmt.Println("requested:", requested, "shown:", box.Checked)
	// Output: requested: [true] shown: false
}

// Without OnChange a Switch keeps its own state.
func ExampleSwitch() {
	sw := &kit.Switch{Label: "Airplane mode"}
	doc, ctx := mount(sw)
	_ = doc.Click("button")
	_ = ctx.Commit()
	fmt.Println("on:", sw.Checked)
	// Output: on: true
}

// A TabsModel holds the selected value that Tabs, TabsTrigger and TabsContent
// share; changing it from code moves the selection.
func ExampleTabsModel() {
	m := kit.NewTabsModel("account")
	m.OnChange(func(v string) { fmt.Println("changed to", v) })
	fmt.Println(m.Value())
	m.SetValue("password")
	fmt.Println(m.Value())
	// Output:
	// account
	// changed to password
	// password
}

// Button's variant and size are plain strings; the constants name the
// published values. The accessible name comes from Label for an icon
// button, otherwise from the content.
func ExampleButton() {
	b := &kit.Button{Variant: kit.ButtonOutline, Size: kit.SizeIconSm, Label: "Save", AriaHasPopup: "dialog", AriaExpanded: "false"}
	doc, _ := mount(b)
	for _, n := range doc.FindByRole("button", "Save") {
		class, _ := n.Attr("class")
		popup, _ := n.Attr("aria-haspopup")
		fmt.Println(doc.Role(n), doc.AccessibleName(n), class, popup)
	}
	// Output: button Save btn variant-outline size-icon-sm dialog
}

// Separator is a line; Decorative takes it out of the accessibility tree.
func ExampleSeparator() {
	doc, _ := mount(&kit.Separator{Orientation: "vertical"})
	fmt.Println(len(doc.FindByRole("separator", "")))
	doc, _ = mount(&kit.Separator{Decorative: true})
	fmt.Println(len(doc.FindByRole("separator", "")))
	// Output:
	// 1
	// 0
}

// A MarkdownEditor keeps its own text: typing edits it, OnSubmit fires on
// Ctrl+Enter when SubmitOnModEnter is set, and Text reads it back.
func ExampleMarkdownEditor() {
	var sent string
	ed := &kit.MarkdownEditor{
		Mode:             "autosize",
		SubmitOnModEnter: true,
		OnSubmit:         func(s string) { sent = s },
	}
	doc, ctx := mount(ed)
	_ = doc.Click(".sink")
	for _, r := range "# hi" {
		_ = doc.Input(".sink", string(r), false)
		_ = ctx.Commit()
	}
	_ = doc.PressOn(".sink", "Enter", changeset.ModControl)
	_ = ctx.Commit()
	fmt.Printf("%q %q\n", ed.Text(), sent)
	// Output: "# hi" "# hi"
}
