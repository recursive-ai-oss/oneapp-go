package kit

import "recursiveai.org/go/oneui"

// Button variants, for the Variant parameter. The zero value is ButtonDefault.
const (
	ButtonDefault     ButtonVariant = "default"
	ButtonSecondary   ButtonVariant = "secondary"
	ButtonDestructive ButtonVariant = "destructive"
	ButtonOutline     ButtonVariant = "outline"
	ButtonGhost       ButtonVariant = "ghost"
	ButtonLink        ButtonVariant = "link"
)

// Button sizes, for the Size parameter. The zero value is SizeDefault.
const (
	SizeDefault Size = "default"
	SizeXs      Size = "xs"
	SizeSm      Size = "sm"
	SizeLg      Size = "lg"
	SizeIcon    Size = "icon"
	SizeIconXs  Size = "icon-xs"
	SizeIconSm  Size = "icon-sm"
	SizeIconLg  Size = "icon-lg"
)

// Button is a push button; its content is the label. An icon size needs
// Label, since the content is then a picture.
type Button struct {
	oneui.Base
	// ID is the element's id, so a Label can activate the button.
	ID string `oneui:"param"`
	// Type is the button's type: "button" (the default) or "submit".
	Type string `oneui:"param"`
	// Variant is one of the variant constants; empty means ButtonDefault.
	Variant ButtonVariant `oneui:"param"`
	// Size is one of the Size constants; empty means SizeDefault.
	Size Size `oneui:"param"`
	// Label is the accessible name when the content has no text.
	Label string `oneui:"param"`
	// AriaHasPopup is the aria-haspopup value ("dialog", "menu", "listbox",
	// ...) for a button that opens a popup; empty leaves the attribute off.
	AriaHasPopup string `oneui:"param"`
	// AriaExpanded is the aria-expanded value, "true" or "false"; empty leaves
	// the attribute off.
	AriaExpanded string `oneui:"param"`
	// AriaControls is the id of the element the button controls.
	AriaControls string `oneui:"param"`
	// DescribedBy is the id of the element that describes the button.
	DescribedBy string `oneui:"param"`
	// Disabled dims the button to 50 %, blocks its events and takes it out of
	// the Tab order.
	Disabled bool `oneui:"param"`
	// OnClick is called on a click, and on Enter or Space while focused.
	OnClick func() `oneui:"param"`
}

// classes is the element's class list.
func (b *Button) classes() string {
	return "btn variant-" + orDefault(b.Variant) + " size-" + orDefault(b.Size)
}

// buttonType is the type attribute: button unless it is set.
func (b *Button) buttonType() string {
	if b.Type == "" {
		return "button"
	}
	return b.Type
}

func (b *Button) click() {
	if b.OnClick != nil && !b.Disabled {
		b.OnClick()
	}
}

func orDefault[T ~string](s T) string {
	if s == "" {
		return "default"
	}
	return string(s)
}
