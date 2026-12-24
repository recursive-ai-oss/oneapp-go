package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Request is an HTTP request made through the host page.
type Request struct {
	// URL is absolute or relative; a relative URL resolves against the page.
	URL string
	// Method is the HTTP method; empty means GET.
	Method string
	// Header holds request headers by name.
	Header map[string]string
	// Body is the request body, sent as UTF-8 text. It is ignored for GET and
	// HEAD.
	Body string
}

// Response is what the host page answered.
type Response struct {
	// Status is the HTTP status code.
	Status int
	// StatusText is the reason phrase the server sent, possibly empty.
	StatusText string
	// Header holds the response headers with lower-case names; a header sent
	// several times is joined with ", ".
	Header map[string]string
	// Body is the response body decoded as UTF-8 text.
	Body string
}

// OK reports whether the status is 2xx.
func (r *Response) OK() bool { return r != nil && r.Status >= 200 && r.Status < 300 }

// Fetcher sends requests through the host page, so the page decides how a
// request is authenticated. Fetch returns the response for any HTTP status and
// an error (a [*FetchError] with no response) only when none arrived.
type Fetcher interface {
	// Fetch sends the request and returns the response for any HTTP status.
	Fetch(ctx context.Context, req *Request) (*Response, error)
}

// FetcherFunc adapts a function to [Fetcher].
type FetcherFunc func(ctx context.Context, req *Request) (*Response, error)

// Fetch calls f.
func (f FetcherFunc) Fetch(ctx context.Context, req *Request) (*Response, error) { return f(ctx, req) }

// FetchError is returned when a request cannot be completed: no response
// arrived, a helper got a non-2xx status, or a body was not the expected JSON.
// Use errors.As to reach it.
type FetchError struct {
	// Op names the helper or "fetch".
	Op string
	// URL is the request URL.
	URL string
	// Response is the response that arrived, nil when none did.
	Response *Response
	// Err is the cause, nil for a plain bad status.
	Err error
}

// Error names the helper, the address and what went wrong.
func (e *FetchError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "browser: %s %s", e.Op, e.URL)
	if e.Response != nil {
		fmt.Fprintf(&b, ": status %d", e.Response.Status)
	}
	if e.Err != nil {
		fmt.Fprintf(&b, ": %v", e.Err)
	}
	return b.String()
}

// Unwrap returns the cause.
func (e *FetchError) Unwrap() error { return e.Err }

var (
	fetcherMu sync.RWMutex
	fetcher   Fetcher
)

// SetFetcher replaces the fetcher [HostFetcher] returns; tests set a fake.
// nil restores the page's own (the function given to boot({ fetch }), else the
// browser's fetch with credentials included).
func SetFetcher(f Fetcher) {
	fetcherMu.Lock()
	fetcher = f
	fetcherMu.Unlock()
}

// HostFetcher returns the fetcher in use.
func HostFetcher() Fetcher {
	fetcherMu.RLock()
	f := fetcher
	fetcherMu.RUnlock()
	if f != nil {
		return f
	}
	return pageFetcher()
}

// Send sends req through [HostFetcher].
func Send(ctx context.Context, req *Request) (*Response, error) {
	if req == nil {
		return nil, &FetchError{Op: "send", Err: errors.New("nil request")}
	}
	return HostFetcher().Fetch(ctx, req)
}

// GetJSON GETs url through [HostFetcher] and decodes the JSON body into T. A
// non-2xx status or a body that is not the expected JSON is a [*FetchError]
// holding the response.
func GetJSON[T any](ctx context.Context, url string) (T, error) {
	return doJSON[T](ctx, "GetJSON", &Request{URL: url, Method: "GET", Header: map[string]string{"accept": "application/json"}})
}

// PostJSON POSTs in encoded as JSON to url and decodes the JSON answer into
// Out, with the same errors as [GetJSON].
func PostJSON[Out any](ctx context.Context, url string, in any) (Out, error) {
	var zero Out
	b, err := json.Marshal(in)
	if err != nil {
		return zero, &FetchError{Op: "PostJSON", URL: url, Err: err}
	}
	return doJSON[Out](ctx, "PostJSON", &Request{URL: url, Method: "POST", Body: string(b),
		Header: map[string]string{"accept": "application/json", "content-type": "application/json"}})
}

func doJSON[T any](ctx context.Context, op string, req *Request) (T, error) {
	var out T
	res, err := Send(ctx, req)
	if err != nil {
		var fe *FetchError
		if errors.As(err, &fe) {
			return out, err
		}
		return out, &FetchError{Op: op, URL: req.URL, Err: err}
	}
	if !res.OK() {
		return out, &FetchError{Op: op, URL: req.URL, Response: res}
	}
	if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
		return out, &FetchError{Op: op, URL: req.URL, Response: res, Err: err}
	}
	return out, nil
}
