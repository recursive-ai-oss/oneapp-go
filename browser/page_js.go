//go:build js && wasm

package browser

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"syscall/js"

	"recursiveai.org/go/oneapp/settings"
	"recursiveai.org/go/oneplatform/share"
	"recursiveai.org/go/oneui"
)

// Print opens the browser's print dialog for the page (window.print).
func Print() error {
	if member("print").Type() != js.TypeFunction {
		return ErrDeviceUnavailable
	}
	js.Global().Call("print")
	return nil
}

// DevicePixelRatio returns the screen pixels per CSS pixel, which holds the
// browser's zoom and the display's scale. It is 1 where the page does not say.
func DevicePixelRatio() float64 {
	if v := member("devicePixelRatio"); v.Type() == js.TypeNumber && v.Float() > 0 {
		return v.Float()
	}
	return 1
}

// Share hands text, a web address and files to the browser's share interface
// (the Web Share API). Start it from a click or key press; it blocks until the
// person is done, so call it from a goroutine. A request that breaks a rule,
// or has a file given by path, matches share.ErrInvalid. A browser that cannot
// share returns a [*share.UnavailableError] with a reason; closing the sheet
// is share.Canceled.
func Share(ctx context.Context, r share.Request) (share.Status, error) {
	if err := checkShare(r); err != nil {
		return 0, err
	}
	unavailable := func(reason string) (share.Status, error) {
		return 0, &share.UnavailableError{Reason: reason}
	}
	nav := member("navigator")
	if !nav.Truthy() || nav.Get("share").Type() != js.TypeFunction {
		return unavailable("this browser has no share interface")
	}
	data := js.Global().Get("Object").New()
	for k, v := range map[string]string{"title": r.Title, "text": r.Text, "url": r.URL} {
		if v != "" {
			data.Set(k, v)
		}
	}
	if len(r.Files) > 0 {
		files := js.Global().Get("Array").New()
		for _, f := range r.Files {
			b := js.Global().Get("Uint8Array").New(len(f.Data))
			js.CopyBytesToJS(b, f.Data)
			files.Call("push", js.Global().Get("File").New([]any{b}, f.Name, map[string]any{"type": f.Type}))
		}
		data.Set("files", files)
	}
	if nav.Get("canShare").Type() == js.TypeFunction && !nav.Call("canShare", data).Bool() {
		return unavailable("this browser will not share this content")
	}
	_, err := await(ctx, nav.Call("share", data))
	var de *domError
	switch {
	case err == nil:
		return share.Completed, nil
	case errors.As(err, &de) && de.name == "AbortError":
		return share.Canceled, nil
	case errors.As(err, &de):
		return unavailable("the browser refused: " + de.name)
	}
	return 0, err
}

// LocalStorage keeps the settings of the app named appID in the page's
// localStorage, per origin, for [settings.OpenStorage]. An empty appID matches
// [ErrAppID]; a browser that refuses a read or write (a full quota, storage
// switched off) answers that call with an error.
func LocalStorage(appID string) (settings.Storage, error) {
	if appID == "" {
		return nil, ErrAppID
	}
	return localStorage("oneapp:" + appID + ":"), nil
}

type localStorage string

// storageCall turns the exception a storage call throws into an error.
func storageCall(method string, args ...any) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			je, ok := r.(js.Error)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("browser: local storage: %w", je)
		}
	}()
	// Reading the property itself throws where storage is switched off, and
	// only a call, unlike Get, hands an exception back to Go.
	s := js.Global().Get("Reflect").Call("get", js.Global(), "localStorage")
	return s.Call(method, args...), nil
}

func (p localStorage) Read(name string) ([]byte, error) {
	v, err := storageCall("getItem", string(p)+name)
	if err != nil {
		return nil, err
	}
	if v.Type() != js.TypeString {
		return nil, fs.ErrNotExist
	}
	return []byte(v.String()), nil
}

func (p localStorage) Write(name string, data []byte) error {
	_, err := storageCall("setItem", string(p)+name, string(data))
	return err
}

// NodeOf returns the DOM node behind a node id of the element's component, as
// an oneui.ElementRef gives it, for a call the component model does not make.
// It returns null for an id that names no node and after unmount.
func (h *ElementHost) NodeOf(n oneui.NodeID) js.Value {
	if h.dead || h.dom == nil || n == 0 {
		return js.Null()
	}
	if v := h.dom.Node(n); v.Truthy() {
		return v
	}
	return js.Null()
}

// IsFullscreen reports whether the element is the page's fullscreen element.
func (h *ElementHost) IsFullscreen() bool {
	if h.dead {
		return false
	}
	return h.el.Call("getRootNode").Get("fullscreenElement").Equal(h.el)
}

// SetFullscreen shows the element fullscreen, or leaves fullscreen when the
// element has it (Fullscreen API). A browser enters it only from a click or key
// press and refuses otherwise. It blocks until the page has changed, so call it
// from a goroutine.
func (h *ElementHost) SetFullscreen(ctx context.Context, on bool) error {
	if h.dead {
		return ErrDisposed
	}
	if !on {
		if !h.IsFullscreen() {
			return nil
		}
		_, err := await(ctx, js.Global().Get("document").Call("exitFullscreen"))
		return err
	}
	if h.el.Get("requestFullscreen").Type() != js.TypeFunction {
		return ErrDeviceUnavailable
	}
	_, err := await(ctx, h.el.Call("requestFullscreen"))
	return err
}
