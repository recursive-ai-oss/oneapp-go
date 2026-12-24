//go:build !(js && wasm)

package browser

import (
	"context"
	"errors"
)

// errNoPage is what the page fetcher answers outside a page.
var errNoPage = errors.New("not running in a web page")

// pageFetcher is the default fetcher; outside a page there is none, so every
// request fails with a [*FetchError] and no response.
func pageFetcher() Fetcher {
	return FetcherFunc(func(_ context.Context, req *Request) (*Response, error) {
		return nil, &FetchError{Op: "fetch", URL: req.URL, Err: errNoPage}
	})
}
