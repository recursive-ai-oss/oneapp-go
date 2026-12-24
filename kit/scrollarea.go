package kit

import "recursiveai.org/go/oneui"

// ScrollArea clips its content to the box the page gives it (set the size on
// the ID or from a wrapper) and scrolls it.
type ScrollArea struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Width and Height are CSS lengths for the box ("200px"); empty leaves the size to the page.
	Width, Height string `oneui:"param"`
	// Orientation is "vertical", "horizontal", or "" for both.
	Orientation Orientation `oneui:"param"`
}

// classes is the element's class list.
func (s *ScrollArea) classes() string {
	switch s.Orientation {
	case "vertical", "horizontal":
		return "scroll-area " + string(s.Orientation)
	}
	return "scroll-area"
}
