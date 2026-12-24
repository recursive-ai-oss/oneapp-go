package kit

import "recursiveai.org/go/oneui"

// Separator is a 1 px line. It has role=separator with aria-orientation, or
// role=none when Decorative.
type Separator struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Orientation is "" or "horizontal", or "vertical".
	Orientation Orientation `oneui:"param"`
	// Decorative removes the separator from the accessibility tree (role=none).
	Decorative bool `oneui:"param"`
}

// role is the role attribute.
func (s *Separator) role() string {
	if s.Decorative {
		return "none"
	}
	return "separator"
}

// ariaOrientation is the aria-orientation attribute; absent when decorative.
func (s *Separator) ariaOrientation() string {
	if s.Decorative {
		return ""
	}
	return s.orientation()
}

// classes is the element's class list.
func (s *Separator) classes() string { return "separator " + s.orientation() }

func (s *Separator) orientation() string {
	if s.Orientation == "vertical" {
		return "vertical"
	}
	return "horizontal"
}
