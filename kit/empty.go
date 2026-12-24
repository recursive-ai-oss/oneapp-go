package kit

import "recursiveai.org/go/oneui"

// Empty is the "nothing here yet" panel. Its parts are EmptyHeader (with
// EmptyMedia, EmptyTitle and EmptyDescription) and EmptyContent.
type Empty struct{ oneui.Base }

// EmptyHeader holds an empty state's media, title and description.
type EmptyHeader struct{ oneui.Base }

// EmptyMedia is the picture or icon of an empty state.
type EmptyMedia struct {
	oneui.Base
	// Variant is "" or "default" (no frame), or "icon" (a 32 px muted tile).
	Variant MediaVariant `oneui:"param"`
}

// classes is the element's class list.
func (m *EmptyMedia) classes() string { return "media variant-" + orDefault(m.Variant) }

// EmptyTitle is an empty state's title.
type EmptyTitle struct{ oneui.Base }

// EmptyDescription is an empty state's secondary text.
type EmptyDescription struct{ oneui.Base }

// EmptyContent holds an empty state's actions.
type EmptyContent struct{ oneui.Base }

// Item is a row with media, text and actions. A click handler goes on the tag
// as on:click.
type Item struct {
	oneui.Base
	// Variant is "" or "default", "outline" or "muted".
	Variant ItemVariant `oneui:"param"`
	// Size is "" or "default", "sm" or "xs".
	Size Size `oneui:"param"`
	// Interactive shows the pointer and tints the row under it.
	Interactive bool `oneui:"param"`
}

// classes is the element's class list.
func (i *Item) classes() string {
	c := "item variant-" + orDefault(i.Variant) + " size-" + orDefault(i.Size)
	if i.Interactive {
		c += " interactive"
	}
	return c
}

// ItemMedia is an item's leading picture, avatar or icon.
type ItemMedia struct {
	oneui.Base
	// Variant is "" or "default", "icon" or "image" (a 40 px clipped tile).
	Variant MediaVariant `oneui:"param"`
}

// classes is the element's class list.
func (m *ItemMedia) classes() string { return "media variant-" + orDefault(m.Variant) }

// ItemContent is the column that holds an item's title and description.
type ItemContent struct{ oneui.Base }

// ItemTitle is an item's title.
type ItemTitle struct{ oneui.Base }

// ItemDescription is an item's secondary text.
type ItemDescription struct{ oneui.Base }

// ItemActions holds an item's buttons.
type ItemActions struct{ oneui.Base }

// ItemHeader is a full-width row above an item's content.
type ItemHeader struct{ oneui.Base }

// ItemFooter is a full-width row below an item's content.
type ItemFooter struct{ oneui.Base }

// ItemSeparator is a rule between items.
type ItemSeparator struct{ oneui.Base }

// ItemGroup is a list of items: role=list.
type ItemGroup struct{ oneui.Base }
