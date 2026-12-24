package kit_test

import (
	"testing"

	"recursiveai.org/go/oneapp/kit"
)

// A model keeps every listener until that listener is removed.
func TestModelListenersAddAndRemove(t *testing.T) {
	tabs, side := kit.NewTabsModel("a"), kit.NewSidebarModel(true)
	first, second := 0, 0
	remove := tabs.OnChange(func(string) { first++ })
	tabs.OnChange(func(string) { second++ })
	drop := side.OnChange(func(bool) { first++ })
	side.OnChange(func(bool) { second++ })
	tabs.SetValue("b")
	side.Toggle()
	remove()
	drop()
	tabs.SetValue("c")
	side.Toggle()
	if first != 2 || second != 4 {
		t.Fatalf("calls = %d and %d, want 2 and 4", first, second)
	}
}
