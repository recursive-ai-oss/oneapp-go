//go:build js && wasm

package browser

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"syscall/js"
	"time"

	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneplatform/location"
	"recursiveai.org/go/oneplatform/share"
)

// pageHost is what a custom element's components reach through [host.Of]. A
// WebAssembly program has one thread, so a done function run from a goroutine
// is on the component's.
type pageHost struct{ host.Unsupported }

// PortableHost implements [host.Provider].
func (commitSink) PortableHost() host.Host { return pageHost{} }

func reply(done func(error), err error) {
	if done != nil {
		done(err)
	}
}

// OpenURL opens the address in a new browsing context. A browser that blocks
// the window does not say so.
func (pageHost) OpenURL(address string, done func(error)) {
	u, err := url.Parse(address)
	if err == nil && u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto" && u.Scheme != "tel" {
		err = fmt.Errorf("browser: only http, https, mailto and tel addresses are opened, not %q", u.Scheme)
	}
	if err == nil {
		if member("open").Type() != js.TypeFunction {
			err = ErrDeviceUnavailable
		} else {
			js.Global().Call("open", address, "_blank", "noopener")
		}
	}
	reply(done, err)
}

// Notify shows a notification through the Notifications API, asking for
// permission the first time, which a browser allows from a click or key press.
func (pageHost) Notify(n host.Notification, done func(error)) {
	api := member("Notification")
	if api.Type() != js.TypeFunction {
		reply(done, ErrDeviceUnavailable)
		return
	}
	var ask js.Value
	if api.Get("permission").String() == "default" {
		ask = api.Call("requestPermission")
	}
	go func() {
		if ask.Truthy() {
			if _, err := await(context.Background(), ask); err != nil {
				reply(done, err)
				return
			}
		}
		if api.Get("permission").String() != "granted" {
			reply(done, ErrPermissionDenied)
			return
		}
		reply(done, show(api, n))
	}()
}

// show makes the notification. A browser that only shows them from a service
// worker throws.
func show(api js.Value, n host.Notification) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(js.Error); ok {
				err = fmt.Errorf("%w: %v", ErrDeviceUnavailable, e)
				return
			}
			panic(r)
		}
	}()
	options := map[string]any{"body": n.Body}
	if n.ID != "" {
		options["tag"] = n.ID
	}
	shown := api.New(n.Title, options)
	if n.OnClick != nil {
		var click, closed js.Func
		click = js.FuncOf(func(js.Value, []js.Value) any { n.OnClick(); return nil })
		closed = js.FuncOf(func(js.Value, []js.Value) any { click.Release(); closed.Release(); return nil })
		shown.Set("onclick", click)
		shown.Set("onclose", closed)
	}
	return nil
}

func (pageHost) Share(r share.Request, done func(share.Status, error)) {
	go func() {
		status, err := Share(context.Background(), r)
		if done != nil {
			done(status, err)
		}
	}()
}

func (pageHost) ReadClipboard(done func(string, error)) {
	c := clipboard()
	if !c.Truthy() || c.Get("readText").Type() != js.TypeFunction {
		if done != nil {
			done("", ErrDeviceUnavailable)
		}
		return
	}
	text := c.Call("readText")
	go func() {
		v, err := await(context.Background(), text)
		s := ""
		if err == nil {
			s = v.String()
		}
		if done != nil {
			done(s, refused(err))
		}
	}()
}

func (pageHost) WriteClipboard(s string, done func(error)) {
	c := clipboard()
	if !c.Truthy() || c.Get("writeText").Type() != js.TypeFunction {
		reply(done, ErrDeviceUnavailable)
		return
	}
	written := c.Call("writeText", s)
	go func() {
		_, err := await(context.Background(), written)
		reply(done, refused(err))
	}()
}

// refused reads a clipboard rejection as the refusal of permission it is.
func refused(err error) error {
	if errors.Is(err, ErrCanceled) {
		return fmt.Errorf("%w: %v", ErrPermissionDenied, err)
	}
	return err
}

func (pageHost) Locate(o location.Options, maxAge time.Duration, done func(location.Position, error)) {
	go func() {
		p, err := Locate(context.Background(), o, maxAge)
		if done != nil {
			done(p, err)
		}
	}()
}

func (pageHost) Capture(o host.CaptureOptions, done func(host.File, error)) {
	go func() {
		f, err := Capture(context.Background(), o)
		if done != nil {
			done(f, err)
		}
	}()
}

func (pageHost) ConfirmPresence(reason string, done func(error)) {
	go func() { reply(done, ConfirmPresence(context.Background(), reason)) }()
}

func (pageHost) Print(done func(error)) { reply(done, Print()) }
