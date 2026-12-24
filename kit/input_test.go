package kit

import (
	"testing"

	"recursiveai.org/go/oneui/oneuitest"
)

func TestInputSubmitAndChange(t *testing.T) {
	var changed, submitted []string
	in := &Input{
		ID:       "q",
		OnChange: func(s string) { changed = append(changed, s) },
		OnSubmit: func(s string) { submitted = append(submitted, s) },
	}
	page := oneuitest.Mount(t, in)
	page.Type("input", "hello")
	page.Press("input", "Enter")
	if len(submitted) != 1 || submitted[0] != "hello" {
		t.Fatalf("submitted %q, changed %q", submitted, changed)
	}
	if len(changed) == 0 || changed[len(changed)-1] != "hello" {
		t.Fatalf("changed %q", changed)
	}
	page.Press("input", "a")
	if len(submitted) != 1 {
		t.Fatalf("another key submitted: %q", submitted)
	}
	// An echoed value is what the field submits.
	in.SetValue("edited")
	page.Ctx.Commit()
	page.Press("input", "Enter")
	if len(submitted) != 2 || submitted[1] != "edited" {
		t.Fatalf("submitted %q", submitted)
	}
	in.SetDisabled(true)
	page.Ctx.Commit()
	page.Press("input", "Enter")
	if len(submitted) != 2 {
		t.Fatalf("a disabled field submitted: %q", submitted)
	}
}

func TestSwitchOnToggle(t *testing.T) {
	var got []bool
	s := &Switch{OnChange: func(v bool) { got = append(got, v) }}
	page := oneuitest.Mount(t, s)
	page.Click("button")
	if len(got) != 1 || !got[0] || s.Checked {
		t.Fatalf("requested %v, checked %v", got, s.Checked)
	}
}

func TestSelectBoxTriggerText(t *testing.T) {
	m := NewSelectModel()
	b := &SelectBox{Model: m, Placeholder: "Pick", TriggerText: "Auto, using Mic"}
	page := oneuitest.Mount(t, b)
	if got := page.Text(".value"); got != "Auto, using Mic" {
		t.Fatalf("trigger %q", got)
	}
	b.SetTriggerText("")
	page.Ctx.Commit()
	if got := page.Text(".value"); got != "Pick" {
		t.Fatalf("trigger %q after clearing", got)
	}
}
