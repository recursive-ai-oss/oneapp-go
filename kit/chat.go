package kit

import (
	"recursiveai.org/go/oneui"
)

// Bubble is one chat message's surface. Its parts are BubbleContent,
// BubbleButton and BubbleReactions. It is as wide as its text up to 80 % of
// the row.
type Bubble struct {
	oneui.Base
	// Variant is "" or "default", "secondary", "muted", "tinted", "outline",
	// "ghost" (the whole row, no surface) or "destructive".
	Variant BubbleVariant `oneui:"param"`
	// Align is "" or "start", or "end".
	Align Align `oneui:"param"`
}

// variantName is the data-variant attribute.
func (b *Bubble) variantName() string { return orDefault(b.Variant) }

// classes is the element's class list.
func (b *Bubble) classes() string {
	c := "bubble"
	if b.Align == "end" {
		c += " end"
	}
	if b.Variant == "ghost" {
		c += " ghost"
	}
	return c
}

// BubbleContent is the bubble's text.
type BubbleContent struct{ oneui.Base }

// BubbleButton is a button shaped like a bubble, for suggested replies.
type BubbleButton struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// press calls OnClick.
func (b *BubbleButton) press() {
	if b.OnClick != nil {
		b.OnClick()
	}
}

// BubbleReactions is the pill of reactions on a bubble's edge: role=img, so
// give it an aria-label.
type BubbleReactions struct {
	oneui.Base
	// Side is "" or "bottom", or "top".
	Side Side `oneui:"param"`
	// Align is "" or "end", or "start".
	Align Align `oneui:"param"`
}

// classes is the element's class list.
func (r *BubbleReactions) classes() string {
	side, align := "bottom", "end"
	if r.Side == "top" {
		side = "top"
	}
	if r.Align == "start" {
		align = "start"
	}
	return "reactions " + side + " " + align
}

// BubbleGroup stacks one sender's bubbles.
type BubbleGroup struct{ oneui.Base }

// Message is a chat row: MessageAvatar beside MessageContent.
type Message struct {
	oneui.Base
	// Align is "" or "start", or "end", which mirrors the row.
	Align Align `oneui:"param"`
}

// classes is the element's class list.
func (m *Message) classes() string {
	if m.Align == "end" {
		return "message end"
	}
	return "message"
}

// MessageGroup stacks messages.
type MessageGroup struct{ oneui.Base }

// MessageAvatar is the sender's 32 px picture.
type MessageAvatar struct{ oneui.Base }

// MessageContent holds a message's header, surface and footer.
type MessageContent struct{ oneui.Base }

// MessageHeader is the line above a message.
type MessageHeader struct{ oneui.Base }

// MessageFooter is the line under a message.
type MessageFooter struct{ oneui.Base }

// Marker is a note between messages. Add role=status for text that streams.
type Marker struct {
	oneui.Base
	// Variant is "" or "default", "border" or "separator" (a labelled rule).
	Variant MarkerVariant `oneui:"param"`
}

// classes is the element's class list.
func (m *Marker) classes() string {
	switch m.Variant {
	case "border", "separator":
		return "marker " + string(m.Variant)
	}
	return "marker"
}

// MarkerIcon is a marker's 16 px icon.
type MarkerIcon struct{ oneui.Base }

// MarkerContent is a marker's text.
type MarkerContent struct{ oneui.Base }

// Trace is a list of the steps a program took.
type Trace struct{ oneui.Base }

// TraceLine is one step with a status mark; its detail goes inside.
type TraceLine struct {
	oneui.Base
	// Status is "" or "done", "running", "error" or "pending".
	Status TraceStatus `oneui:"param"`
	// Title names the step.
	Title string `oneui:"param"`
}

// statusName is the data-status attribute.
func (t *TraceLine) statusName() string {
	switch t.Status {
	case "running", "error", "pending":
		return string(t.Status)
	}
	return "done"
}

// classes is the element's class list.
func (t *TraceLine) classes() string { return "line " + t.statusName() }

// mark is the status sign.
func (t *TraceLine) mark() string {
	switch t.statusName() {
	case "running":
		return "\u25d0"
	case "error":
		return "\u00d7"
	case "pending":
		return "\u25cb"
	}
	return "\u2713"
}

// TraceDescription is secondary text in a step's detail.
type TraceDescription struct{ oneui.Base }

// TraceCollapsible is a step whose detail hangs under a disclosure button.
// With OnOpenChange set it is controlled: it shows only Open.
type TraceCollapsible struct {
	oneui.Base
	// Title names the step.
	Title string `oneui:"param"`
	// Detail is preformatted text shown while open; content inside the tag
	// follows it.
	Detail string `oneui:"param"`
	// Status is "" or "done", "running", "error" or "pending".
	Status TraceStatus `oneui:"param"`
	// Open is the state shown (and, uncontrolled, the starting state).
	Open bool `oneui:"param"`
	// OnOpenChange receives the requested state.
	OnOpenChange func(bool) `oneui:"param"`

	own *bool
}

// isOpen reports whether the detail is shown.
func (t *TraceCollapsible) isOpen() bool {
	if t.own != nil && t.OnOpenChange == nil {
		return *t.own
	}
	return t.Open
}

// expanded is the aria-expanded attribute.
func (t *TraceCollapsible) expanded() string { return boolString(t.isOpen()) }

// toggle requests the opposite state.
func (t *TraceCollapsible) toggle() {
	want := !t.isOpen()
	if t.OnOpenChange != nil {
		t.OnOpenChange(want)
	} else {
		t.own = &want
	}
	t.InvalidateAll()
}
