// Package focusfixture is a page with a sheet and a navigation menu, for the
// tests of where the focus goes when a key opens a layer.
package focusfixture

import (
	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

//go:generate go run recursiveai.org/go/oneapp/cmd/oneapp generate -use recursiveai.org/go/oneapp/kit

// Layers is the page.
type Layers struct {
	oneui.Base

	sheet *kit.Overlay
}

// New returns the page with everything closed.
func New() *Layers { return &Layers{sheet: kit.NewOverlay()} }

func (l *Layers) sheetModel() *kit.Overlay { return l.sheet }

func (l *Layers) links() []kit.NavigationItem {
	return []kit.NavigationItem{{Value: "products", Label: "Products", Links: []kit.NavigationLink{
		{Href: "#editor", Value: "editor", Title: "Editor", Description: "Write and edit."},
	}}}
}
