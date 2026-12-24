//go:build !(js && wasm)

package browser_test

import (
	"context"
	"fmt"

	"recursiveai.org/go/oneapp/browser"
)

// Tests install a fake fetcher, so code that talks to the host page runs
// without one.
func ExampleSetFetcher() {
	browser.SetFetcher(browser.FetcherFunc(func(_ context.Context, r *browser.Request) (*browser.Response, error) {
		return &browser.Response{Status: 200, Body: `{"name":"Ada"}`}, nil
	}))
	defer browser.SetFetcher(nil)

	user, err := browser.GetJSON[struct{ Name string }](context.Background(), "/api/user")
	fmt.Println(user.Name, err)
	// Output: Ada <nil>
}
