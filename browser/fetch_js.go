//go:build js && wasm

package browser

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"
)

// pageFetcher is the default fetcher: it goes through the page's glue, which
// uses the function given to boot({ fetch }) and otherwise the browser's fetch
// with credentials included.
func pageFetcher() Fetcher { return jsFetcher{} }

type jsFetcher struct{}

type fetchResult struct {
	Status     int               `json:"status"`
	StatusText string            `json:"statusText"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
}

// Fetch implements [Fetcher]. It must not block the page's thread while the
// request is in flight, so it waits on a channel the promise callbacks fill:
// call it from a goroutine, never from inside a page callback that has to
// return first.
func (jsFetcher) Fetch(ctx context.Context, req *Request) (*Response, error) {
	fail := func(err error) (*Response, error) { return nil, &FetchError{Op: "fetch", URL: req.URL, Err: err} }
	if err := install(); err != nil {
		return fail(err)
	}
	method := req.Method
	if method == "" {
		method = "GET"
	}
	hdr, err := json.Marshal(nonNil(req.Header))
	if err != nil {
		return fail(err)
	}
	type outcome struct {
		text string
		err  error
	}
	done := make(chan outcome, 1)
	var then, catch js.Func
	// The callbacks free themselves when the promise settles, so a request abandoned by its context
	// leaves nothing behind and its late answer calls no released function.
	release := func() { then.Release(); catch.Release() }
	then = js.FuncOf(func(_ js.Value, a []js.Value) any {
		done <- outcome{text: a[0].String()}
		release()
		return nil
	})
	catch = js.FuncOf(func(_ js.Value, a []js.Value) any {
		msg := "request failed"
		if len(a) > 0 {
			if m := a[0].Get("message"); m.Type() == js.TypeString {
				msg = m.String()
			} else {
				msg = a[0].String()
			}
		}
		done <- outcome{err: errors.New(msg)}
		release()
		return nil
	})
	p := js.Global().Get("oneappBrowser").Call("hostFetch", req.URL, method, string(hdr), req.Body)
	p.Call("then", then).Call("catch", catch)
	select {
	case o := <-done:
		if o.err != nil {
			return fail(o.err)
		}
		var r fetchResult
		if err := json.Unmarshal([]byte(o.text), &r); err != nil {
			return fail(err)
		}
		return &Response{Status: r.Status, StatusText: r.StatusText, Header: nonNil(r.Headers), Body: r.Body}, nil
	case <-ctx.Done():
		return fail(ctx.Err())
	}
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
