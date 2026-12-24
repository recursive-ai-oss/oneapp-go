//go:build js && wasm

package browser

import (
	"syscall/js"

	"recursiveai.org/go/oneapp/router"
)

// AttachRouter gives each screen of an app its own address under basePath,
// follows the browser's back and forward buttons and starts on the address the
// page was opened with. The current entry's title becomes the document's title.
// Call it once per router; after detach the router and the page go their own
// ways. The server has to answer every address under basePath with the page.
// A basePath that does not start with a slash matches [ErrBasePath].
func AttachRouter(r *router.Router, basePath string) (detach func(), err error) {
	if !member("history").Truthy() {
		return func() {}, ErrDeviceUnavailable
	}
	s, err := attachRouter(r, basePath, jsHistory{})
	if err != nil {
		return func() {}, err
	}
	pop := js.FuncOf(func(js.Value, []js.Value) any { s.popped(); return nil })
	js.Global().Call("addEventListener", "popstate", pop)
	return func() {
		if s.dead {
			return
		}
		s.dead = true
		s.unlisten()
		js.Global().Call("removeEventListener", "popstate", pop)
		pop.Release()
	}, nil
}

// jsHistory is the page's history and location.
type jsHistory struct{}

func (jsHistory) location() string {
	l := js.Global().Get("location")
	return l.Get("pathname").String() + l.Get("search").String()
}

func (jsHistory) state() (id, index int, ok bool) {
	v := js.Global().Get("history").Get("state")
	if v.Type() != js.TypeObject || v.Get("oneappEntry").Type() != js.TypeNumber || v.Get("oneappIndex").Type() != js.TypeNumber {
		return 0, 0, false
	}
	return v.Get("oneappEntry").Int(), v.Get("oneappIndex").Int(), true
}

func entryState(id, index int) map[string]any {
	return map[string]any{"oneappEntry": id, "oneappIndex": index}
}

func (jsHistory) push(id, index int, url string) {
	js.Global().Get("history").Call("pushState", entryState(id, index), "", url)
}

func (jsHistory) replace(id, index int, url string) {
	js.Global().Get("history").Call("replaceState", entryState(id, index), "", url)
}

func (jsHistory) traverse(delta int) { js.Global().Get("history").Call("go", delta) }

func (jsHistory) title() string { return js.Global().Get("document").Get("title").String() }

func (jsHistory) setTitle(t string) { js.Global().Get("document").Set("title", t) }
