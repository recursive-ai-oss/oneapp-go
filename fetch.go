package oneapp

import (
	"context"
	"errors"
	"net/url"
	"time"

	"recursiveai.org/go/onerender"
)

// Fetcher loads what an http or https address in a page names: a picture, a
// style sheet, a font. It runs on its own goroutine and ctx ends when the app
// closes or after 30 seconds. The library opens no network connections
// itself, so a program that shows network pictures supplies one, usually a few
// lines over net/http. An answer larger than 64 MiB counts as a failure.
type Fetcher func(ctx context.Context, address string) ([]byte, error)

// WithFetcher sets the app's [Fetcher]. A page is laid out without what it
// names at first and again when the answer arrives, as in a browser. Each
// address is asked for once per app, whether it succeeds or not.
func WithFetcher(f Fetcher) Option { return appOption(func(c *config) { c.Fetcher = f }) }

const (
	fetchTimeout = 30 * time.Second
	// The bounds on what pages can make an app fetch and keep.
	maxFetchAddresses = 1024
	maxFetchParallel  = 6
	maxFetchKept      = 256 << 20
)

// fetches holds what an app has fetched. It belongs to the UI goroutine.
type fetches struct {
	done   map[string]fetched
	wait   map[string]bool
	queue  []string
	active int
	kept   int
	ctx    context.Context
	cancel context.CancelFunc
}

type fetched struct {
	data []byte
	ok   bool
}

func isNetworkAddress(ref string) bool {
	u, err := url.Parse(ref)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// fetchedResource answers from what has been fetched, and starts the fetch of
// an address asked about for the first time.
func (a *App) fetchedResource(ref string) ([]byte, bool) {
	f := &a.fetch
	if a.cfg.Fetcher == nil || !isNetworkAddress(ref) {
		return nil, false
	}
	if r, ok := f.done[ref]; ok {
		return r.data, r.ok
	}
	if f.wait[ref] || len(f.wait)+len(f.done) >= maxFetchAddresses {
		return nil, false
	}
	if f.wait == nil {
		f.wait, f.done = map[string]bool{}, map[string]fetched{}
		f.ctx, f.cancel = context.WithCancel(context.Background())
	}
	f.wait[ref] = true
	f.queue = append(f.queue, ref)
	a.startFetches()
	return nil, false
}

// fetchPending reports whether an address is still on its way.
func (a *App) fetchPending(ref string) bool { return a.fetch.wait[ref] }

func (a *App) startFetches() {
	f := &a.fetch
	for f.active < maxFetchParallel && len(f.queue) > 0 {
		ref, fn, parent := f.queue[0], a.cfg.Fetcher, f.ctx
		f.queue = f.queue[1:]
		f.active++
		go func() {
			ctx, cancel := context.WithTimeout(parent, fetchTimeout)
			defer cancel()
			var data []byte
			err := errors.New("oneapp: the fetcher panicked")
			defer func() {
				// A panic in the program's fetcher is a failed fetch.
				_ = recover()
				a.Post(func() { a.fetchDone(ref, data, err) })
			}()
			data, err = fn(ctx, ref)
		}()
	}
}

func (a *App) fetchDone(ref string, data []byte, err error) {
	f := &a.fetch
	f.active--
	delete(f.wait, ref)
	ok := err == nil && len(data) <= maxLocalResource && f.kept+len(data) <= maxFetchKept
	if !ok {
		data = nil
	}
	f.kept += len(data)
	f.done[ref] = fetched{data, ok}
	for _, w := range a.windows {
		if !w.closed && w.doc != nil {
			w.doc.ResourceArrived(ref)
			w.a11yDirty = true
		}
	}
	a.startFetches()
}

func (a *App) stopFetches() {
	if a.fetch.cancel != nil {
		a.fetch.cancel()
	}
}

// loadResources are the resolver and the "not yet" answer of a window's page.
func (w *Window) loadResources() (onerender.Resolver, onerender.PendingFunc) {
	// An app that names no base address and supplies no sheets links only its
	// own.
	local := pageResources(w.spec.Stylesheets, w.spec.Stylesheets == nil && w.spec.BaseURL == "")
	return func(ref string) ([]byte, bool) {
		if b, ok := assetFile(w.app.cfg.Assets, ref); ok {
			return b, true
		}
		if b, ok := local(ref); ok {
			return b, true
		}
		return w.app.fetchedResource(ref)
	}, w.app.fetchPending
}
