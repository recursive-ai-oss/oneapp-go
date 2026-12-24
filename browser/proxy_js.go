//go:build js && wasm

package browser

import (
	"fmt"
	"sync"
	"syscall/js"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// ErrNoProxy is returned (wrapped) when a component asks for the typed proxy of
// a custom element whose tag has no [DefineProxy] binding.
var ErrNoProxy = fmt.Errorf("browser: no element proxy: call DefineProxy for the tag before the component mounts")

// proxyBinding builds the proxy of one element.
type proxyBinding func(el js.Value) (proxy any, stop func())

var (
	proxyMu       sync.Mutex
	proxyBindings = map[string]proxyBinding{}
)

// DefineProxy tells the browser host how to build the typed proxy of the
// custom element tag, the struct a template names with `//oneui:element`
// and reaches through a [oneui.ProxyRef]. The page's element already receives
// the template's properties as real JavaScript values (a boolean, a number,
// null or text, by the change set's value kind), so the proxy only has to
// carry the other direction: bind subscribes to the element's DOM events and
// raises the proxy's [oneui.Signal] fields from them, for which [Listen] is the
// helper. It runs once per element, after the commit that created the element
// has been applied, on the page's single thread. The function it returns, which
// may be nil, runs when the component that owns the element is unmounted; use
// it to remove the listeners.
//
//	browser.DefineProxy("x-player", func(el js.Value, p *PlayerProxy) func() {
//		return browser.Listen(el, "time-changed", func(e js.Value) {
//			p.TimeChanged.Raise(e.Get("detail").String())
//		})
//	})
//
// It does not register the element with the page; the page defines <x-player>
// itself, or a component does with [Define]. An invalid tag wraps
// [ErrInvalidTag], a nil bind [ErrNilFunc], a tag bound twice [ErrDefined].
func DefineProxy[P any](tag string, bind func(el js.Value, p *P) (stop func())) error {
	if !validTag(tag) {
		return fmt.Errorf("%w: %q", ErrInvalidTag, tag)
	}
	if bind == nil {
		return fmt.Errorf("%w: proxy binding of %q", ErrNilFunc, tag)
	}
	proxyMu.Lock()
	defer proxyMu.Unlock()
	if _, ok := proxyBindings[tag]; ok {
		return fmt.Errorf("%w: proxy of %q", ErrDefined, tag)
	}
	proxyBindings[tag] = func(el js.Value) (any, func()) {
		p := new(P)
		return p, bind(el, p)
	}
	return nil
}

// Listen calls fn for every DOM event of type typ that reaches el, and returns
// the function that removes the listener. It is the usual body of a
// [DefineProxy] binding.
func Listen(el js.Value, typ string, fn func(event js.Value)) (stop func()) {
	cb := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			fn(args[0])
		}
		return nil
	})
	el.Call("addEventListener", typ, cb)
	return func() {
		el.Call("removeEventListener", typ, cb)
		cb.Release()
	}
}

// proxies is the [oneui.ElementProxyHost] of one mounted element: it keeps one
// proxy per node and the functions that stop them.
type proxies struct {
	node  func(changeset.NodeID) js.Value
	byID  map[changeset.NodeID]any
	stops []func()
	// canvases holds the drawing context of each canvas element asked for.
	canvases map[changeset.NodeID]*any
}

var _ oneui.ElementProxyHost = (*commitSink)(nil)

// ElementProxy returns the proxy of the element node, building it on the first
// request.
func (s commitSink) ElementProxy(node changeset.NodeID, tag string) (any, error) {
	if p, ok := s.px.byID[node]; ok {
		return p, nil
	}
	proxyMu.Lock()
	bind := proxyBindings[tag]
	proxyMu.Unlock()
	if bind == nil {
		return nil, fmt.Errorf("%w (<%s>)", ErrNoProxy, tag)
	}
	el := s.px.node(node)
	if !el.Truthy() {
		return nil, fmt.Errorf("browser: <%s>: node %d is not in the page", tag, node)
	}
	p, stop := bind(el)
	s.px.byID[node] = p
	if stop != nil {
		s.px.stops = append(s.px.stops, stop)
	}
	return p, nil
}

// stop removes every listener the element's proxies made.
func (x *proxies) stop() {
	for _, f := range x.stops {
		f()
	}
	x.stops = nil
}
