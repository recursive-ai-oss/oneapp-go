package kit

import "recursiveai.org/go/oneui"

// itemCore is what the three kinds of menu item share. The generated code
// reads Disabled, Text and the helpers below; fire is per kind.
func tabIndex(disabled bool) string {
	if disabled {
		return ""
	}
	// Tab order lets the menu list its choosable items; the menu itself
	// handles Tab, so the items are never reached by it.
	return "0"
}

func disabledAttr(d bool) string {
	if d {
		return "true"
	}
	return ""
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// DropdownMenuItem is a choice in a [DropdownMenu]. Text is its label (and
// what typing a letter matches); the default slot may add a shortcut or an
// icon after it. Choosing it calls OnSelect and closes the menu, unless
// KeepOpen is set.
type DropdownMenuItem struct {
	oneui.Base
	// Text is the label.
	Text string `oneui:"param"`
	// OnSelect runs when the item is chosen.
	OnSelect func() `oneui:"param"`
	// Disabled dims the item and takes it out of the keyboard path.
	Disabled bool `oneui:"param"`
	// Destructive draws it in the destructive colour.
	Destructive bool `oneui:"param"`
	// Inset indents it to line up with items that have a check mark.
	Inset bool `oneui:"param"`
	// KeepOpen leaves the menu open after the item is chosen.
	KeepOpen bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Self oneui.ElementRef
}

// tabIndex is the item's tabindex attribute: "0" unless disabled.
func (i *DropdownMenuItem) tabIndex() string { return tabIndex(i.Disabled) }

// disabledAttr is the aria-disabled attribute: "true" or empty.
func (i *DropdownMenuItem) disabledAttr() string { return disabledAttr(i.Disabled) }

// OnMounted registers the item with the menu around it.
func (i *DropdownMenuItem) OnMounted() {
	i.AtDispose(registerEntry(i.Context(), i.Self.Node(), i))
}

func (i *DropdownMenuItem) entryText() string   { return i.Text }
func (i *DropdownMenuItem) entryDisabled() bool { return i.Disabled }
func (i *DropdownMenuItem) fire() bool {
	if i.OnSelect != nil {
		i.OnSelect()
	}
	return !i.KeepOpen
}

// DropdownMenuCheckboxItem is a menu item with a check mark. Choosing it
// calls OnSelect, where the app flips the state Checked is bound to; the menu
// stays open unless CloseOnSelect is set.
type DropdownMenuCheckboxItem struct {
	oneui.Base
	// Text is the label.
	Text string `oneui:"param"`
	// Checked shows the check mark and sets aria-checked.
	Checked bool `oneui:"param"`
	// OnSelect runs when the item is chosen.
	OnSelect func() `oneui:"param"`
	// Disabled dims the item and takes it out of the keyboard path.
	Disabled bool `oneui:"param"`
	// CloseOnSelect closes the menu after the item is chosen.
	CloseOnSelect bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Self oneui.ElementRef
}

// tabIndex is the item's tabindex attribute: "0" unless disabled.
func (i *DropdownMenuCheckboxItem) tabIndex() string { return tabIndex(i.Disabled) }

// disabledAttr is the aria-disabled attribute: "true" or empty.
func (i *DropdownMenuCheckboxItem) disabledAttr() string { return disabledAttr(i.Disabled) }

// checkedAttr is the aria-checked attribute, "true" or "false".
func (i *DropdownMenuCheckboxItem) checkedAttr() string { return boolStr(i.Checked) }

// OnMounted registers the item with the menu around it.
func (i *DropdownMenuCheckboxItem) OnMounted() {
	i.AtDispose(registerEntry(i.Context(), i.Self.Node(), i))
}

func (i *DropdownMenuCheckboxItem) entryText() string   { return i.Text }
func (i *DropdownMenuCheckboxItem) entryDisabled() bool { return i.Disabled }
func (i *DropdownMenuCheckboxItem) fire() bool {
	if i.OnSelect != nil {
		i.OnSelect()
	}
	return i.CloseOnSelect
}

// DropdownMenuRadioItem is one of a group of exclusive menu choices. Checked
// marks the current one; choosing another calls its OnSelect. The menu stays
// open unless CloseOnSelect is set.
type DropdownMenuRadioItem struct {
	oneui.Base
	// Text is the label.
	Text string `oneui:"param"`
	// Checked shows the mark and sets aria-checked.
	Checked bool `oneui:"param"`
	// OnSelect runs when the item is chosen.
	OnSelect func() `oneui:"param"`
	// Disabled dims the item and takes it out of the keyboard path.
	Disabled bool `oneui:"param"`
	// CloseOnSelect closes the menu after the item is chosen.
	CloseOnSelect bool `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Self oneui.ElementRef
}

// tabIndex is the item's tabindex attribute: "0" unless disabled.
func (i *DropdownMenuRadioItem) tabIndex() string { return tabIndex(i.Disabled) }

// disabledAttr is the aria-disabled attribute: "true" or empty.
func (i *DropdownMenuRadioItem) disabledAttr() string { return disabledAttr(i.Disabled) }

// checkedAttr is the aria-checked attribute, "true" or "false".
func (i *DropdownMenuRadioItem) checkedAttr() string { return boolStr(i.Checked) }

// OnMounted registers the item with the menu around it.
func (i *DropdownMenuRadioItem) OnMounted() {
	i.AtDispose(registerEntry(i.Context(), i.Self.Node(), i))
}

func (i *DropdownMenuRadioItem) entryText() string   { return i.Text }
func (i *DropdownMenuRadioItem) entryDisabled() bool { return i.Disabled }
func (i *DropdownMenuRadioItem) fire() bool {
	if i.OnSelect != nil {
		i.OnSelect()
	}
	return i.CloseOnSelect
}

// DropdownMenuLabel is a non-interactive heading inside a menu.
type DropdownMenuLabel struct{ oneui.Base }

// DropdownMenuSeparator is a thin rule between groups of items.
type DropdownMenuSeparator struct{ oneui.Base }

// DropdownMenuShortcut is dimmed text pushed to the end of an item (for
// example a key chord).
type DropdownMenuShortcut struct{ oneui.Base }
