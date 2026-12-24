// Package host is what a component can ask of whatever runs it, a native window
// or a web page:
//
//	func (c *Card) Copy() { host.Of(c.Context()).WriteClipboard(c.Text, nil) }
//
// It links no drawing engine, so a package of components that uses it builds as
// small for the browser as one that does not; package oneapp does not, and
// components that should run in both places import this one instead.
//
// Every method is called on the goroutine that runs the component, and every
// done function runs on it too. A done function may be nil, and may be called
// before the method that took it returns. What a host cannot do is an error
// matching [errors.ErrUnsupported].
package host

import (
	"errors"
	"fmt"
	"time"

	"recursiveai.org/go/oneplatform/location"
	"recursiveai.org/go/oneplatform/share"
	"recursiveai.org/go/oneui"
)

var (
	// ErrCanceled means the person dismissed or refused the prompt.
	ErrCanceled = errors.New("host: canceled")
	// ErrPermissionDenied means the person or a policy refused access.
	ErrPermissionDenied = errors.New("host: permission denied")
	// ErrNotVerified means the person could not be verified.
	ErrNotVerified = errors.New("host: the person was not verified")
)

// Host is what runs a component.
//
// Methods may be added to it, so an implementation of your own, a fake in a
// test for instance, embeds [Unsupported] and defines what it needs.
type Host interface {
	// OpenURL opens an http, https, mailto or tel address outside the app.
	OpenURL(address string, done func(error))
	// Notify shows a notification.
	Notify(n Notification, done func(error))
	// Share hands text, a web address and files to the system's share
	// interface. The status says whether the person completed or dismissed it.
	Share(r share.Request, done func(share.Status, error))
	// ReadClipboard reads the clipboard's text.
	ReadClipboard(done func(text string, err error))
	// WriteClipboard puts text on the clipboard.
	WriteClipboard(text string, done func(error))
	// Locate asks once where the device is. A fix older than maxAge is not
	// taken. A refusal matches location.ErrPermissionDenied.
	Locate(o location.Options, maxAge time.Duration, done func(location.Position, error))
	// Capture takes a photograph or records a video with the device's camera.
	Capture(o CaptureOptions, done func(File, error))
	// ConfirmPresence asks the person to prove it is them; a nil error means
	// they did. reason is shown where the prompt can show one.
	ConfirmPresence(reason string, done func(error))
	// Print opens the print dialog for the page. A nil error means the dialog
	// did its work or was closed; not every host can tell which.
	Print(done func(error))
	// OpenWindow opens another window showing a component.
	OpenWindow(w Window) error
}

// Notification is a message for the system's notification area.
type Notification struct {
	// ID names it; showing one with the ID of one still up replaces it. An
	// empty ID is given one.
	ID          string
	Title, Body string
	// OnClick runs when the person clicks the notification.
	OnClick func()
}

// CaptureOptions says what a capture asks the camera for. The zero value is a
// photograph with the camera facing away from the person.
type CaptureOptions struct {
	// Video records instead of taking a photograph.
	Video bool
	// Front prefers the camera facing the person.
	Front bool
}

// File is a file a host hands over, such as a photograph.
type File struct {
	// Name is the file's name and Type its media type.
	Name, Type string
	// Data is the file's content.
	Data []byte
}

// Window describes another window to open.
type Window struct {
	// Title is the window's title; empty takes the host's default.
	Title string
	// Width and Height are in logical pixels; 0 takes the host's default.
	Width, Height int
	// Root makes the component the window shows.
	Root func() oneui.Component
}

// Provider is implemented by the change-set sink of a host, which is how [Of]
// finds the host of a component. A test that mounts a component on a sink of its
// own can implement it to supply a fake.
type Provider interface {
	// PortableHost returns the host of the components mounted on the sink.
	PortableHost() Host
}

// Of returns the host of a mounted component, from its Context. It is never nil:
// for a component that runs on no host, one that supports nothing.
func Of(ctx *oneui.Context) Host {
	if ctx != nil {
		if p, ok := ctx.ElementProxies().(Provider); ok {
			if h := p.PortableHost(); h != nil {
				return h
			}
		}
	}
	return Unsupported{}
}

// Unsupported is a host that can do nothing: every method answers an error
// matching [errors.ErrUnsupported].
type Unsupported struct{}

var errUnsupported = fmt.Errorf("host: %w", errors.ErrUnsupported)

func answer(done func(error)) {
	if done != nil {
		done(errUnsupported)
	}
}

func answerWith[T any](done func(T, error)) {
	if done != nil {
		var zero T
		done(zero, errUnsupported)
	}
}

// OpenURL implements [Host].
func (Unsupported) OpenURL(_ string, done func(error)) { answer(done) }

// Notify implements [Host].
func (Unsupported) Notify(_ Notification, done func(error)) { answer(done) }

// Share implements [Host].
func (Unsupported) Share(_ share.Request, done func(share.Status, error)) { answerWith(done) }

// ReadClipboard implements [Host].
func (Unsupported) ReadClipboard(done func(string, error)) { answerWith(done) }

// WriteClipboard implements [Host].
func (Unsupported) WriteClipboard(_ string, done func(error)) { answer(done) }

// Locate implements [Host].
func (Unsupported) Locate(_ location.Options, _ time.Duration, done func(location.Position, error)) {
	answerWith(done)
}

// Capture implements [Host].
func (Unsupported) Capture(_ CaptureOptions, done func(File, error)) { answerWith(done) }

// ConfirmPresence implements [Host].
func (Unsupported) ConfirmPresence(_ string, done func(error)) { answer(done) }

// Print implements [Host].
func (Unsupported) Print(done func(error)) { answer(done) }

// OpenWindow implements [Host].
func (Unsupported) OpenWindow(Window) error { return errUnsupported }
