package kit

import (
	"math"
	"strconv"

	"recursiveai.org/go/oneui"
)

// TypographyH1 is a page heading (36 px, extra bold) as an h1.
type TypographyH1 struct{ oneui.Base }

// TypographyH2 is a section heading (30 px) with a rule under it, as an h2.
type TypographyH2 struct{ oneui.Base }

// TypographyH3 is a 24 px heading, an h3.
type TypographyH3 struct{ oneui.Base }

// TypographyH4 is a 20 px heading, an h4.
type TypographyH4 struct{ oneui.Base }

// TypographyP is a paragraph of body text (16/28 px); one that follows a
// sibling has 24 px above it.
type TypographyP struct{ oneui.Base }

// TypographyLead is a large muted introduction.
type TypographyLead struct{ oneui.Base }

// TypographyLarge is 18 px semibold text.
type TypographyLarge struct{ oneui.Base }

// TypographySmall is 14 px medium text.
type TypographySmall struct{ oneui.Base }

// TypographyMuted is 14 px secondary text.
type TypographyMuted struct{ oneui.Base }

// TypographyBlockquote is a quotation with a rule at its start.
type TypographyBlockquote struct{ oneui.Base }

// TypographyList is a bulleted ul; write the li elements inside it.
type TypographyList struct{ oneui.Base }

// TypographyInlineCode is a run of code inside text.
type TypographyInlineCode struct{ oneui.Base }

// TypographyTable is the scrolling box around a table in running text; write
// the table inside it.
type TypographyTable struct{ oneui.Base }

// Kbd is a keycap.
type Kbd struct{ oneui.Base }

// KbdGroup is a row of keycaps.
type KbdGroup struct{ oneui.Base }

// Skeleton is a pulsing placeholder box, hidden from assistive technology.
// Size it with the style or class attribute.
type Skeleton struct{ oneui.Base }

// Spinner is a turning 16 px mark in the current text colour, with
// role=status.
type Spinner struct {
	oneui.Base
	// Label is the accessible name; empty means "Loading".
	Label string `oneui:"param"`
}

// name is the spinner's accessible name.
func (s *Spinner) name() string {
	if s.Label == "" {
		return "Loading"
	}
	return s.Label
}

// AspectRatio is a box as wide as its container whose height follows from
// Ratio.
type AspectRatio struct {
	oneui.Base
	// Ratio is width over height. Zero, negative and non-finite values mean 1.
	Ratio float64 `oneui:"param"`
}

// css is the box's aspect-ratio value.
func (a *AspectRatio) css() string {
	r := a.Ratio
	if !(r > 0) || math.IsInf(r, 0) {
		r = 1
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}

// DirectionProvider sets the text direction of what is inside it.
type DirectionProvider struct {
	oneui.Base
	// Direction is "ltr" (the default) or "rtl".
	Direction Direction `oneui:"param"`
}

// dir is the dir attribute.
func (d *DirectionProvider) dir() string {
	if d.Direction == "rtl" {
		return "rtl"
	}
	return "ltr"
}
