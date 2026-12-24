package kit

import "recursiveai.org/go/oneui"

// Avatar is a round picture with initials behind it. The initials stay
// visible when the picture is missing or fails to load.
type Avatar struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Src is the picture's URL, usually a data: URI; empty shows only the initials.
	Src string `oneui:"param"`
	// Alt is the picture's text alternative.
	Alt string `oneui:"param"`
	// Fallback is the initials.
	Fallback string `oneui:"param"`
	// Size is "sm" (24 px), "" or "default" (32 px) or "lg" (40 px).
	Size Size `oneui:"param"`
}

// classes is the element's class list.
func (a *Avatar) classes() string { return "avatar size-" + orDefault(a.Size) }
