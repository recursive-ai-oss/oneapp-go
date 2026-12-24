package kit

import "recursiveai.org/go/oneui"

// Card is a bordered surface. Its parts are CardHeader (with CardTitle,
// CardDescription and CardAction), CardContent and CardFooter; the footer runs
// to the card's edge.
type Card struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Size is "" or "default", or "sm" for a card with tighter spacing.
	Size Size `oneui:"param"`
}

// classes is the element's class list.
func (c *Card) classes() string { return "card size-" + orDefault(c.Size) }

// CardHeader holds a card's title, description and action.
type CardHeader struct{ oneui.Base }

// CardTitle is a card's title.
type CardTitle struct{ oneui.Base }

// CardDescription is a card's secondary text.
type CardDescription struct{ oneui.Base }

// CardAction is placed at the top right of the header.
type CardAction struct{ oneui.Base }

// CardContent is a card's body.
type CardContent struct{ oneui.Base }

// CardFooter is a card's bottom row.
type CardFooter struct {
	oneui.Base
	// Orientation is Horizontal (the default) or Vertical, which stacks the footer's children in a column.
	Orientation Orientation `oneui:"param"`
}

// classes is the element's class list.
func (f *CardFooter) classes() string {
	if f.Orientation == Vertical {
		return "footer vertical"
	}
	return "footer"
}
