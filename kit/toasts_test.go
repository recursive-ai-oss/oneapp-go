package kit_test

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneapp/kit"
)

// Each window has its own context and with it its own toasts.
func TestToastsStayInTheirWindow(t *testing.T) {
	first, second := &kit.Toaster{}, &kit.Toaster{}
	a, actx := mount(first)
	b, bctx := mount(second)
	kit.SuccessToast(first.Context(), "Saved")
	_, _ = actx.Commit(), bctx.Commit()
	if !strings.Contains(a.HTML(), "Saved") {
		t.Fatal("the window that showed the toast does not have it")
	}
	if strings.Contains(b.HTML(), "Saved") {
		t.Fatal("the other window shows it too")
	}
}

// The zero TabsModel works.
func TestZeroTabsModel(t *testing.T) {
	m := &kit.TabsModel{}
	got := ""
	m.OnChange(func(v string) { got = v })
	m.SetValue("b")
	if m.Value() != "b" || got != "b" {
		t.Fatalf("value %q, heard %q", m.Value(), got)
	}
}
