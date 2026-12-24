package oneapp

import (
	"recursiveai.org/go/oneapp/canvas"
	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneui/changeset"
)

// Page is a window's document: what the components write to, open to a program
// that wants to look up elements, listen to them, change them or draw on a
// canvas. It is used on the UI goroutine.
type Page interface {
	// Find returns the first element matching the selector.
	Find(selector string) (changeset.NodeID, bool)
	// On calls fn for events of the given type that reach the element, in the
	// bubbling phase. The returned function removes the listener.
	On(n changeset.NodeID, typ string, fn func(*changeset.Event)) (remove func())
	// RaiseEvent dispatches an event at an element, as a custom element does
	// for its own: data travels as the event's value.
	RaiseEvent(n changeset.NodeID, typ, data string, bubbles bool) error
	// BoundingClientRect returns the element's box in CSS pixels of the
	// viewport.
	BoundingClientRect(n changeset.NodeID) (changeset.Rect, bool)

	// SetTextContent replaces the content of an element with a text.
	SetTextContent(n changeset.NodeID, text string) error
	// SetAttribute sets an attribute of an element.
	SetAttribute(n changeset.NodeID, name, value string) error
	// SetClass adds or removes a class of an element.
	SetClass(n changeset.NodeID, class string, on bool) error
	// SetStyle sets one inline style property of an element.
	SetStyle(n changeset.NodeID, property, value string) error
	// Focus moves the keyboard focus to an element.
	Focus(n changeset.NodeID) error
	// Edit applies changes to the page as one change set of the program's own.
	Edit(changes ...changeset.Change) error

	// ShowDialog shows a dialog element without making it modal.
	ShowDialog(n changeset.NodeID) error
	// ShowModal shows a dialog element as a modal one.
	ShowModal(n changeset.NodeID) error
	// CloseDialog closes a dialog element, setting its return value when one is
	// given.
	CloseDialog(n changeset.NodeID, returnValue ...string) error
	// ReturnValue is the value a dialog element was last closed with.
	ReturnValue(n changeset.NodeID) string
	// ShowPopover shows an element that has a popover attribute.
	ShowPopover(n changeset.NodeID) error
	// HidePopover hides a popover.
	HidePopover(n changeset.NodeID) error

	// Canvas returns the 2D drawing context of the first canvas element
	// matching the selector.
	Canvas(selector string, opts ...canvas.Option) (*canvas.Context, error)
}

var _ Page = (*native.Document)(nil)

// MaxValueLength is the limit the document applies.
var _ = [1]struct{}{}[MaxValueLength-native.MaxValueLength]

// ElementHook receives what components do with custom elements, which a window
// cannot run itself. One that also implements [oneui.ElementProxyHost] supplies
// typed proxies. Its methods are called on the UI goroutine.
type ElementHook interface {
	// SetProperty is called for every property a component sets on a custom
	// element. value is nil, a string, a bool or a float64.
	SetProperty(node changeset.NodeID, tag, name string, value any) error
	// AddListener and RemoveListener report the event types listened for.
	AddListener(node changeset.NodeID, typ string)
	RemoveListener(node changeset.NodeID, typ string)
	// Created reports a new element after the change set that made it was
	// applied.
	Created(node changeset.NodeID, tag string)
	// Removed reports an element that left the document.
	Removed(node changeset.NodeID)
}

// ErrNoElementProxy is returned (wrapped) when a component asks for the typed
// proxy of a custom element and the window's [ElementHook] supplies none.
var ErrNoElementProxy = native.ErrNoProxy

// MaxValueLength is the longest attribute value, text node or style value a
// page holds, in bytes.
const MaxValueLength = 1 << 20
