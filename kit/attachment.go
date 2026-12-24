package kit

import "recursiveai.org/go/oneui"

// Attachment is a file card. Its parts are AttachmentMedia, AttachmentContent
// (with AttachmentTitle and AttachmentDescription), AttachmentActions and
// AttachmentTrigger.
type Attachment struct {
	oneui.Base
	// State is "" or "done", "idle" (dashed), "uploading", "processing" or
	// "error" (destructive title and border).
	State AttachmentState `oneui:"param"`
	// Size is "" or "default", "sm" or "xs".
	Size Size `oneui:"param"`
	// Orientation is "" or "horizontal", or "vertical".
	Orientation Orientation `oneui:"param"`
}

// stateName is the data-state attribute.
func (a *Attachment) stateName() string {
	if a.State == "" {
		return "done"
	}
	return string(a.State)
}

// sizeName is the data-size attribute.
func (a *Attachment) sizeName() string { return orDefault(a.Size) }

// orientationName is the data-orientation attribute.
func (a *Attachment) orientationName() string {
	if a.Orientation == "vertical" {
		return "vertical"
	}
	return "horizontal"
}

// classes is the element's class list.
func (a *Attachment) classes() string {
	return "attachment state-" + a.stateName() + " size-" + a.sizeName() + " " + a.orientationName()
}

// AttachmentMedia is the file's icon or preview.
type AttachmentMedia struct{ oneui.Base }

// AttachmentContent holds the file's title and description.
type AttachmentContent struct{ oneui.Base }

// AttachmentTitle is the file's name, cut with an ellipsis when too long.
type AttachmentTitle struct{ oneui.Base }

// AttachmentDescription is the line under the name.
type AttachmentDescription struct{ oneui.Base }

// AttachmentActions holds the card's buttons; they stay clickable above the
// trigger.
type AttachmentActions struct{ oneui.Base }

// AttachmentAction is a 24 px icon button on a card.
type AttachmentAction struct {
	oneui.Base
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// press calls OnClick.
func (a *AttachmentAction) press() {
	if a.OnClick != nil {
		a.OnClick()
	}
}

// AttachmentTrigger is a button that covers the whole card behind its actions.
type AttachmentTrigger struct {
	oneui.Base
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnClick is called when the card is pressed.
	OnClick func() `oneui:"param"`
}

// press calls OnClick.
func (a *AttachmentTrigger) press() {
	if a.OnClick != nil {
		a.OnClick()
	}
}

// AttachmentGroup is a row of cards that scrolls sideways.
type AttachmentGroup struct{ oneui.Base }
