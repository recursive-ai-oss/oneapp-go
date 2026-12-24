package kit_test

import (
	"slices"
	"testing"

	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

// A parent hears a layer open and close without wiring its model.
func TestOnOpenChange(t *testing.T) {
	for _, c := range []struct {
		name string
		make func(*kit.Overlay, func(bool)) oneui.Component
	}{
		{"Dialog", func(m *kit.Overlay, f func(bool)) oneui.Component { return &kit.Dialog{Model: m, OnOpenChange: f} }},
		{"AlertDialog", func(m *kit.Overlay, f func(bool)) oneui.Component { return &kit.AlertDialog{Model: m, OnOpenChange: f} }},
		{"Drawer", func(m *kit.Overlay, f func(bool)) oneui.Component { return &kit.Drawer{Model: m, OnOpenChange: f} }},
		{"Popover", func(m *kit.Overlay, f func(bool)) oneui.Component { return &kit.Popover{Model: m, OnOpenChange: f} }},
		{"DropdownMenu", func(m *kit.Overlay, f func(bool)) oneui.Component {
			return &kit.DropdownMenu{Model: m, OnOpenChange: f}
		}},
	} {
		var got []bool
		m := kit.NewOverlay()
		_, ctx := mount(c.make(m, func(open bool) { got = append(got, open) }))
		m.Show()
		_ = ctx.Commit()
		m.Hide()
		_ = ctx.Commit()
		if !slices.Equal(got, []bool{true, false}) {
			t.Errorf("%s: OnOpenChange heard %v", c.name, got)
		}
	}
}
