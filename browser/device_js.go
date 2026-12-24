//go:build js && wasm

package browser

import (
	"context"
	"fmt"
	"math"
	"recursiveai.org/go/oneapp/host"
	"syscall/js"
	"time"

	"recursiveai.org/go/oneplatform/location"
)

// maxCapture bounds the file [Capture] reads into memory.
const maxCapture = 64 << 20

func member(names ...string) js.Value {
	v := js.Global()
	for _, n := range names {
		if !v.Truthy() {
			return js.Undefined()
		}
		v = v.Get(n)
	}
	return v
}

func positionOf(p js.Value) location.Position {
	c := p.Get("coords")
	optional := func(name string) *float64 {
		v := c.Get(name)
		// Heading is NaN for a device that stands still (Geolocation API).
		if v.Type() != js.TypeNumber || math.IsNaN(v.Float()) {
			return nil
		}
		f := v.Float()
		return &f
	}
	return location.Position{
		Latitude:         c.Get("latitude").Float(),
		Longitude:        c.Get("longitude").Float(),
		Accuracy:         c.Get("accuracy").Float(),
		Altitude:         optional("altitude"),
		AltitudeAccuracy: optional("altitudeAccuracy"),
		Heading:          optional("heading"),
		Speed:            optional("speed"),
		Time:             time.UnixMilli(int64(p.Get("timestamp").Float())),
	}
}

// positionError maps a GeolocationPositionError code (Geolocation API).
func positionError(e js.Value) error {
	switch e.Get("code").Int() {
	case 1:
		return fmt.Errorf("%w: %w", ErrPermissionDenied, location.ErrPermissionDenied)
	case 3:
		return ErrPositionTimeout
	}
	return ErrPositionUnavailable
}

func positionOptions(o location.Options, maxAge time.Duration) map[string]any {
	if o.Timeout <= 0 {
		o.Timeout = location.DefaultTimeout
	}
	return map[string]any{"enableHighAccuracy": o.HighAccuracy,
		"timeout": o.Timeout.Milliseconds(), "maximumAge": max(maxAge, 0).Milliseconds()}
}

// Locate asks the browser where the device is. o.HighAccuracy asks for
// the best fix, o.Timeout bounds the wait (0 means location.DefaultTimeout) and
// maxAge lets the browser answer with a fix it already has that is no older;
// o.DesktopID means nothing to a page. A refusal matches [ErrPermissionDenied],
// a timeout [ErrPositionTimeout]. It blocks, so call it from a goroutine, never
// from inside an event handler that has to return first.
func Locate(ctx context.Context, o location.Options, maxAge time.Duration) (location.Position, error) {
	geo := member("navigator", "geolocation")
	if !geo.Truthy() {
		return location.Position{}, ErrDeviceUnavailable
	}
	type outcome struct {
		p   location.Position
		err error
	}
	done := make(chan outcome, 1)
	var ok, fail js.Func
	// The callbacks free themselves, so an answer after ctx ended is harmless.
	release := func() { ok.Release(); fail.Release() }
	ok = js.FuncOf(func(_ js.Value, a []js.Value) any {
		done <- outcome{p: positionOf(a[0])}
		release()
		return nil
	})
	fail = js.FuncOf(func(_ js.Value, a []js.Value) any {
		done <- outcome{err: positionError(a[0])}
		release()
		return nil
	})
	geo.Call("getLocate", ok, fail, positionOptions(o, maxAge))
	select {
	case r := <-done:
		return r.p, r.err
	case <-ctx.Done():
		return location.Position{}, ctx.Err()
	}
}

// WatchLocation calls fn with each new position, or with an error, until stop
// is called. The options are those of [Locate]. fn runs on the page's
// thread and must not block.
func WatchLocation(o location.Options, maxAge time.Duration, fn func(location.Position, error)) (stop func(), err error) {
	geo := member("navigator", "geolocation")
	if !geo.Truthy() {
		return func() {}, ErrDeviceUnavailable
	}
	if fn == nil {
		return func() {}, ErrNilFunc
	}
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { fn(positionOf(a[0]), nil); return nil })
	fail := js.FuncOf(func(_ js.Value, a []js.Value) any { fn(location.Position{}, positionError(a[0])); return nil })
	id := geo.Call("watchPosition", ok, fail, positionOptions(o, maxAge))
	stopped := false
	return func() {
		if stopped {
			return
		}
		stopped = true
		geo.Call("clearWatch", id)
		ok.Release()
		fail.Release()
	}, nil
}

// domError is the rejection of a promise, by its DOMException name.
type domError struct {
	name string
	is   error
}

func (e *domError) Error() string { return e.is.Error() + ": " + e.name }
func (e *domError) Unwrap() error { return e.is }

// await waits for a promise. A rejection by the person or a policy
// (NotAllowedError, AbortError) matches [ErrCanceled].
func await(ctx context.Context, promise js.Value) (js.Value, error) {
	type outcome struct {
		v   js.Value
		err error
	}
	done := make(chan outcome, 1)
	var ok, fail js.Func
	release := func() { ok.Release(); fail.Release() }
	ok = js.FuncOf(func(_ js.Value, a []js.Value) any {
		v := js.Undefined()
		if len(a) > 0 {
			v = a[0]
		}
		done <- outcome{v: v}
		release()
		return nil
	})
	fail = js.FuncOf(func(_ js.Value, a []js.Value) any {
		var err error = ErrDeviceUnavailable
		if len(a) > 0 && a[0].Truthy() {
			de := &domError{name: a[0].Get("name").String(), is: ErrDeviceUnavailable}
			if de.name == "NotAllowedError" || de.name == "AbortError" {
				de.is = ErrCanceled
			}
			err = de
		}
		done <- outcome{err: err}
		release()
		return nil
	})
	promise.Call("then", ok, fail)
	select {
	case o := <-done:
		return o.v, o.err
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	}
}

// CapturePhoto is [Capture] of a photograph.
func CapturePhoto(ctx context.Context) (host.File, error) {
	return Capture(ctx, host.CaptureOptions{})
}

// Capture takes a photograph or records a video through a file input with the
// capture attribute (HTML Media Capture). Start it from a click or key press; it
// blocks until the person chooses or cancels, so call it from a goroutine. A
// dismissed chooser matches [ErrCanceled]. A file over 64 MiB is refused.
func Capture(ctx context.Context, o host.CaptureOptions) (host.File, error) {
	doc := member("document")
	if !doc.Truthy() {
		return host.File{}, ErrDeviceUnavailable
	}
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	accept, facing := "image/*", "environment"
	if o.Video {
		accept = "video/*"
	}
	if o.Front {
		facing = "user"
	}
	input.Set("accept", accept)
	input.Call("setAttribute", "capture", facing)
	chosen := make(chan js.Value, 1)
	var change, cancel js.Func
	release := func() { change.Release(); cancel.Release() }
	change = js.FuncOf(func(js.Value, []js.Value) any {
		chosen <- input.Get("files").Index(0)
		return nil
	})
	cancel = js.FuncOf(func(js.Value, []js.Value) any {
		chosen <- js.Undefined()
		return nil
	})
	input.Call("addEventListener", "change", change)
	input.Call("addEventListener", "cancel", cancel)
	defer func() {
		input.Call("removeEventListener", "change", change)
		input.Call("removeEventListener", "cancel", cancel)
		release()
	}()
	input.Call("click")
	var file js.Value
	select {
	case file = <-chosen:
	case <-ctx.Done():
		return host.File{}, ctx.Err()
	}
	if !file.Truthy() {
		return host.File{}, ErrCanceled
	}
	if size := file.Get("size").Float(); size > maxCapture {
		return host.File{}, fmt.Errorf("browser: the capture has %.0f bytes, more than %d", size, maxCapture)
	}
	buf, err := await(ctx, file.Call("arrayBuffer"))
	if err != nil {
		return host.File{}, err
	}
	bytes := js.Global().Get("Uint8Array").New(buf)
	data := make([]byte, bytes.Get("length").Int())
	js.CopyBytesToGo(data, bytes)
	return host.File{Name: file.Get("name").String(), Type: file.Get("type").String(), Data: data}, nil
}

// CanConfirmPresence reports whether the device can verify its user
// (a fingerprint, face or screen lock). It blocks; call it from a goroutine.
func CanConfirmPresence(ctx context.Context) (bool, error) {
	pk := member("PublicKeyCredential")
	if !pk.Truthy() {
		return false, ErrDeviceUnavailable
	}
	v, err := await(ctx, pk.Call("isUserVerifyingPlatformAuthenticatorAvailable"))
	if err != nil {
		return false, err
	}
	return v.Bool(), nil
}

func random(n int) js.Value {
	b := js.Global().Get("Uint8Array").New(n)
	js.Global().Get("crypto").Call("getRandomValues", b)
	return b
}

// ConfirmPresence asks the person to prove they are the device's user, through
// WebAuthn user verification; nil means they did. The credential it makes is
// neither kept nor trusted, so this gates the page's own actions and proves
// nothing to a server. reason is for hosts that can show one; WebAuthn cannot.
// It blocks; call it from a goroutine.
func ConfirmPresence(ctx context.Context, reason string) error {
	creds := member("navigator", "credentials")
	if !creds.Truthy() || !member("PublicKeyCredential").Truthy() {
		return ErrDeviceUnavailable
	}
	name := member("location", "hostname").String()
	options := map[string]any{"publicKey": map[string]any{
		"challenge": random(32),
		"rp":        map[string]any{"name": name},
		"user":      map[string]any{"id": random(16), "name": name, "displayName": name},
		"pubKeyCredParams": []any{
			map[string]any{"type": "public-key", "alg": -7},
			map[string]any{"type": "public-key", "alg": -257},
		},
		"authenticatorSelection": map[string]any{
			"authenticatorAttachment": "platform",
			"userVerification":        "required",
			"residentKey":             "discouraged",
		},
		"attestation": "none",
		"timeout":     60000,
	}}
	_, err := await(ctx, creds.Call("create", options))
	return err
}
