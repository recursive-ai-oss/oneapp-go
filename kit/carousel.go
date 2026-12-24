package kit

import (
	"strconv"

	"recursiveai.org/go/oneui"
)

// CarouselSlide is one slide of a Carousel.
type CarouselSlide struct {
	// ID is the slide's element id.
	ID string
	// Text is what the slide shows.
	Text string
}

// CarouselState is where a carousel is.
type CarouselState struct {
	// Index is the first slide shown; Last is the largest it can be.
	Index, Last int
	// CanPrevious and CanNext report whether the buttons can be pressed.
	CanPrevious, CanNext bool
}

type slideRow struct {
	I                     int
	ID, Name, Text, Basis string
}

// Carousel shows slides one or a few at a time, with Previous and Next buttons
// and the arrow keys.
type Carousel struct {
	oneui.Base
	// Label is the accessible name.
	Label string `oneui:"param"`
	// Slides are the slides' texts.
	Slides []string `oneui:"param"`
	// Items are the slides with ids; used instead of Slides when set.
	Items []CarouselSlide `oneui:"param"`
	// Loop makes the ends meet.
	Loop bool `oneui:"param"`
	// SlidesToShow is how many are on screen; zero means 1.
	SlidesToShow int `oneui:"param"`
	// Orientation is "" or "horizontal", or "vertical".
	Orientation Orientation `oneui:"param"`
	// OnSelect is called after the carousel moves.
	OnSelect func(CarouselState) `oneui:"param"`

	at int
}

func (c *Carousel) count() int {
	if len(c.Items) > 0 {
		return len(c.Items)
	}
	return len(c.Slides)
}

func (c *Carousel) show() int { return max(1, min(c.SlidesToShow, max(c.count(), 1))) }

func (c *Carousel) last() int { return max(c.count()-c.show(), 0) }

// rows are the slides as shown.
func (c *Carousel) rows() []slideRow {
	out := make([]slideRow, c.count())
	basis := num(100/float64(c.show())) + "%"
	for i := range out {
		out[i] = slideRow{I: i, Basis: basis, Name: strconv.Itoa(i+1) + " of " + strconv.Itoa(c.count())}
		if len(c.Items) > 0 {
			out[i].ID, out[i].Text = c.Items[i].ID, c.Items[i].Text
		} else {
			out[i].Text = c.Slides[i]
		}
	}
	return out
}

// offset moves the track to the first slide shown.
func (c *Carousel) offset() string {
	at := float64(min(c.at, c.last())) * 100 / float64(c.show())
	if c.Orientation == "vertical" {
		return "translateY(" + num(-at) + "%)"
	}
	return "translateX(" + num(-at) + "%)"
}

// classes is the element's class list.
func (c *Carousel) classes() string {
	if c.Orientation == "vertical" {
		return "carousel vertical"
	}
	return "carousel"
}

// atStart reports whether Previous is disabled.
func (c *Carousel) atStart() bool { return c.last() == 0 || !c.Loop && c.at <= 0 }

// atEnd reports whether Next is disabled.
func (c *Carousel) atEnd() bool { return c.last() == 0 || !c.Loop && c.at >= c.last() }

func (c *Carousel) move(d int) {
	at := c.at + d
	switch {
	case c.Loop && at < 0:
		at = c.last()
	case c.Loop && at > c.last():
		at = 0
	}
	at = max(0, min(at, c.last()))
	if at == c.at {
		return
	}
	setState(&c.Base, &c.at, at)
	if c.OnSelect != nil {
		c.OnSelect(CarouselState{Index: at, Last: c.last(), CanPrevious: !c.atStart(), CanNext: !c.atEnd()})
	}
}

func (c *Carousel) key(e *oneui.Event) {
	prev, next := "ArrowLeft", "ArrowRight"
	if c.Orientation == "vertical" {
		prev, next = "ArrowUp", "ArrowDown"
	}
	switch e.Key {
	case prev:
		c.move(-1)
	case next:
		c.move(1)
	default:
		return
	}
	e.PreventDefault()
}
