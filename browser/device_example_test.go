package browser_test

import (
	"context"
	"errors"
	"fmt"

	"recursiveai.org/go/oneapp/browser"
	"recursiveai.org/go/oneplatform/location"
)

// Outside a browser every device call reports that it is unavailable.
func ExampleLocate() {
	_, err := browser.Locate(context.Background(), location.Options{}, 0)
	fmt.Println(errors.Is(err, browser.ErrDeviceUnavailable))
	// Output: true
}

func ExampleWatchLocation() {
	stop, err := browser.WatchLocation(location.Options{}, 0, func(p location.Position, err error) {
		fmt.Println(p.Latitude, p.Longitude, err)
	})
	defer stop()
	fmt.Println(err)
	// Output: browser: the device feature is not available: unsupported operation
}

func ExampleCapturePhoto() {
	_, err := browser.CapturePhoto(context.Background())
	fmt.Println(err)
	// Output: browser: the device feature is not available: unsupported operation
}

func ExampleCanConfirmPresence() {
	ok, err := browser.CanConfirmPresence(context.Background())
	fmt.Println(ok, err)
	// Output: false browser: the device feature is not available: unsupported operation
}

func ExampleConfirmPresence() {
	fmt.Println(browser.ConfirmPresence(context.Background(), "Confirm the payment"))
	// Output: browser: the device feature is not available: unsupported operation
}
