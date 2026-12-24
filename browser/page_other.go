//go:build !(js && wasm)

package browser

import (
	"context"

	"recursiveai.org/go/oneapp/router"
	"recursiveai.org/go/oneapp/settings"
	"recursiveai.org/go/oneplatform/share"
)

// Print opens the browser's print dialog for the page.
func Print() error { return ErrDeviceUnavailable }

// DevicePixelRatio returns the screen pixels per CSS pixel: 1 outside a page.
func DevicePixelRatio() float64 { return 1 }

// Share hands text, a web address and files to the browser's share interface.
// Outside a page a valid request is answered a [*share.UnavailableError].
func Share(_ context.Context, r share.Request) (share.Status, error) {
	if err := checkShare(r); err != nil {
		return 0, err
	}
	return 0, &share.UnavailableError{Reason: "not running in a browser"}
}

// LocalStorage keeps settings in a page's localStorage; outside a page there
// is none.
func LocalStorage(appID string) (settings.Storage, error) {
	if appID == "" {
		return nil, ErrAppID
	}
	return nil, ErrDeviceUnavailable
}

// AttachRouter keeps a router in step with the page's address; outside a page
// there is none.
func AttachRouter(*router.Router, string) (detach func(), err error) {
	return func() {}, ErrDeviceUnavailable
}
