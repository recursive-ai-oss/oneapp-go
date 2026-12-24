package kit

import "recursiveai.org/go/oneui"

// Badge is a small label. Variant takes the same constants as Button.
type Badge struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Variant is one of the Button variant constants; empty means ButtonDefault.
	Variant ButtonVariant `oneui:"param"`
}

// classes is the element's class list.
func (b *Badge) classes() string { return "badge variant-" + orDefault(b.Variant) }
