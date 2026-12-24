package kit_test

import (
	"fmt"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/kit"
)

// An Overlay is the open state of a dialog, popover, menu or tooltip; the app
// and the component both change it and both hear about it.
func ExampleOverlay() {
	m := kit.NewOverlay()
	m.OnChange(func() { fmt.Println("open:", m.IsOpen()) })
	m.Show()
	m.Toggle()
	// Output:
	// open: true
	// open: false
}

// A Dialog opens and closes with its model. In a template:
//
//	<Dialog Model="{DlgModel()}" Label="Edit profile">
//	  <DialogHeader>
//	    <DialogTitle DialogID="edit">Edit profile</DialogTitle>
//	    <DialogDescription DialogID="edit">Make changes here.</DialogDescription>
//	  </DialogHeader>
//	  <Input ID="name" Value="{Name}" OnChange="{NameChanged()}" />
//	  <DialogFooter><Button OnClick="{func() { Save() }}">Save</Button></DialogFooter>
//	</Dialog>
func ExampleDialog() {
	m := kit.NewOverlay()
	d := &kit.Dialog{Model: m, Label: "Edit profile"}
	m.Show() // from code: the dialog follows once it is mounted
	_ = d
}

// An AlertDialog asks a question that needs an answer: no close button, no
// dismissal by the backdrop, and focus starts on the first button.
//
//	<AlertDialog Model="{AlertModel()}" Label="Are you sure?">
//	  <DialogFooter>
//	    <Button Variant="outline" OnClick="{func() { Cancel() }}">Cancel</Button>
//	    <Button OnClick="{func() { Confirm() }}">Continue</Button>
//	  </DialogFooter>
//	</AlertDialog>
func ExampleAlertDialog() {
	_ = &kit.AlertDialog{Model: kit.NewOverlay(), Label: "Are you sure?"}
}

// A Popover takes its trigger in the "trigger" slot and anchors a panel to it.
//
//	<Popover Label="Dimensions" Width="288px">
//	  <template slot="trigger"><Button Variant="outline">Dimensions</Button></template>
//	  <Input ID="width" Value="100%" />
//	</Popover>
func ExamplePopover() {
	_ = &kit.Popover{Label: "Dimensions", Width: "288px", Side: "bottom", Align: "start"}
}

// A Tooltip describes the element it wraps; the delay runs on the host clock.
//
//	<Tooltip ID="tip" Text="Add to library">
//	  <button aria-describedby="tip">Add</button>
//	</Tooltip>
func ExampleTooltip() {
	_ = &kit.Tooltip{ID: "tip", Text: "Add to library", DelayMs: 100}
}

// A DropdownMenu lists its items in the default slot.
//
//	<DropdownMenu Label="Account">
//	  <template slot="trigger"><Button Variant="outline">Open</Button></template>
//	  <DropdownMenuLabel>My account</DropdownMenuLabel>
//	  <DropdownMenuItem Text="Profile" OnSelect="{func() { Open("profile") }}" />
//	  <DropdownMenuItem Text="Billing" Disabled />
//	  <DropdownMenuSeparator />
//	  <DropdownMenuCheckboxItem Text="Bookmarks" Checked="{Bookmarks}" OnSelect="{func() { FlipBookmarks() }}" />
//	  <DropdownMenuRadioItem Text="Small" Checked='{Size == "small"}' OnSelect="{func() { SetSize("small") }}" />
//	</DropdownMenu>
func ExampleDropdownMenu() {
	_ = &kit.DropdownMenu{Label: "Account", Model: kit.NewOverlay()}
	_ = &kit.DropdownMenuItem{Text: "Profile", OnSelect: func() {}}
	_ = &kit.DropdownMenuCheckboxItem{Text: "Bookmarks", Checked: true}
	_ = &kit.DropdownMenuRadioItem{Text: "Small", Checked: true}
}

// A SelectModel holds the chosen value; OnChange hears every choice.
//
//	<SelectBox Model="{FruitModel()}" TriggerID="fruit" Placeholder="Select a fruit">
//	  <SelectItem Model="{FruitModel()}" Value="apple" Text="Apple" />
//	  <SelectItem Model="{FruitModel()}" Value="grapes" Text="Grapes" Disabled />
//	</SelectBox>
func ExampleSelectBox() {
	m := kit.NewSelectModel()
	m.OnChange(func(v string) { fmt.Println("chose", v) })
	m.SetValue("apple")
	v, ok := m.Value()
	fmt.Println(v, ok)
	// Output:
	// chose apple
	// apple true
}

// A component shows a toast in its own window: the Toaster of that page, one
// without a Model, shows it.
func ExampleShowToast() {
	page := &kit.Toaster{}
	doc, ctx := mount(page)
	id := kit.ShowToast(page.Context(), kit.Toast{Title: "Event created", Duration: -1})
	_ = ctx.Commit()
	fmt.Println(strings.Contains(doc.HTML(), "Event created"))
	kit.DismissToast(page.Context(), id)
	_ = ctx.Commit()
	fmt.Println(strings.Contains(doc.HTML(), "Event created"))
	// Output:
	// true
	// false
}

// A range calendar: the first click starts the range, the second completes it
// and a third starts over.
func ExampleCalendarModel() {
	m := kit.NewRangeModel()
	m.Today = kit.Date(2026, time.March, 15) // pinned, for a repeatable screen
	m.OnChange(func() {
		a, b := m.Range()
		fmt.Println(a.Format("2006-01-02"), b.Format("2006-01-02"))
	})
	m.SetRange(kit.Date(2026, time.March, 20), kit.Date(2026, time.March, 10)) // earlier one is the start
	// Output:
	// 2026-03-10 2026-03-20
}

// A DatePicker shows the chosen date in a button and opens a calendar.
//
//	<DatePicker TriggerID="picker" Model="{PickerModel()}" Format="January 2, 2006" />
func ExampleDatePicker() {
	_ = &kit.DatePicker{TriggerID: "picker", Model: kit.NewCalendarModel(), Format: "January 2, 2006"}
}

// A Calendar needs only a model; Min, Max and Unavailable limit what can be
// picked.
//
//	<Calendar ID="cal" Bordered Model="{CalModel()}" />
func ExampleCalendar() {
	m := kit.NewCalendarModel()
	m.Min = kit.Date(2026, time.March, 2)
	_ = &kit.Calendar{ID: "cal", Bordered: true, Model: m}
}
