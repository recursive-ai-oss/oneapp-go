//go:build !(js && wasm)

package browser

import (
	"context"
	"recursiveai.org/go/oneapp/host"
	"time"

	"recursiveai.org/go/oneplatform/location"
)

// Locate asks the browser where the device is; see the js/wasm form.
func Locate(context.Context, location.Options, time.Duration) (location.Position, error) {
	return location.Position{}, ErrDeviceUnavailable
}

// WatchLocation calls fn with each new position until stop is called; see the
// js/wasm form.
func WatchLocation(location.Options, time.Duration, func(location.Position, error)) (stop func(), err error) {
	return func() {}, ErrDeviceUnavailable
}

// Capture takes a photograph or records a video; see the js/wasm form.
func Capture(context.Context, host.CaptureOptions) (host.File, error) {
	return host.File{}, ErrDeviceUnavailable
}

// CapturePhoto is [Capture] of a photograph.
func CapturePhoto(context.Context) (host.File, error) { return host.File{}, ErrDeviceUnavailable }

// CanConfirmPresence reports whether the device can verify its user
// (a fingerprint, face or screen lock). It blocks; call it from a goroutine.
func CanConfirmPresence(context.Context) (bool, error) { return false, ErrDeviceUnavailable }

// ConfirmPresence asks the person to prove they are the device's user, through
// WebAuthn user verification; nil means they did. The credential it makes is
// neither kept nor trusted, so this gates the page's own actions and proves
// nothing to a server. reason is for hosts that can show one; WebAuthn cannot.
// It blocks; call it from a goroutine.
func ConfirmPresence(ctx context.Context, reason string) error { return ErrDeviceUnavailable }
