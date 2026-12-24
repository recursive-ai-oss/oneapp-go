package browser_test

import (
	"context"
	"errors"
	"fmt"

	"recursiveai.org/go/oneapp/browser"
	"recursiveai.org/go/oneapp/router"
	"recursiveai.org/go/oneplatform/share"
)

func ExampleShare() {
	// Outside a browser there is nothing to share with.
	_, err := browser.Share(context.Background(), share.Request{URL: "https://example.org"})
	fmt.Println(errors.Is(err, share.ErrUnavailable))
	// Output: true
}

func ExampleLocalStorage() {
	_, err := browser.LocalStorage("")
	fmt.Println(err)
	// Output: browser: local storage needs an app id
}

func ExampleAttachRouter() {
	r, _ := router.New(router.Route{Name: "item", Pattern: "/items/{id}"})
	// The page at /app/items/7 opens on that screen.
	detach, _ := browser.AttachRouter(r, "/app")
	defer detach()
}

func ExamplePrint() {
	if err := browser.Print(); err != nil {
		fmt.Println("no print dialog here")
	}
	fmt.Println(browser.DevicePixelRatio())
	// Output:
	// no print dialog here
	// 1
}
