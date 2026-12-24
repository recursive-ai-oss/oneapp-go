// Package browser runs oneui components in a web page: the browser host of
// OneApp. Each top-level component is registered as a custom element with
// [Define]; a small loader script (oneapp-browser.js, a plain ES module with
// no dependencies) starts the WebAssembly program, and the component model's
// change sets are applied to the real DOM by the oneui browser backend. Layout
// and painting are the browser's.
//
//	// main.go, built with GOOS=js GOARCH=wasm
//	func main() {
//		browser.Define("x-todo", func(h *browser.ElementHost) oneui.Component {
//			return &Todo{Added: func(t string) { h.Emit("added", t) }}
//		}, browser.StringParam("heading", func(t *Todo, v string) { t.SetHeading(v) }))
//		browser.Run() // the page drives the program from here on
//	}
//
// and in the page
//
//	<x-todo heading="Groceries"></x-todo>
//	<script type="module">
//	  import { boot } from './oneapp-browser.js';
//	  await boot({ wasm: './app.wasm' });
//	</script>
//
// [WriteAssets] writes the loader and the toolchain's wasm_exec.js into a
// folder, which together with the built program is a static site for any file
// server.
//
// # Custom elements
//
// An element's component is built when the element is connected (elements
// already in the page upgrade when their tag is defined) and its first commit
// is applied before the connection returns. A disconnected element is unmounted
// after one microtask unless it was connected again by then, so moving an
// element within the document keeps the component and its state; an element
// that stays out is disposed, and attaching it later mounts a fresh component.
// Parameters map an attribute and the camel-case property of the same name
// (due-date and dueDate) to a setter: see [Param], [StringParam], [BoolParam],
// [IntParam] and [Float64Param]. Components raise events to the page with
// [ElementHost.Emit] and [ElementHost.EmitJSON].
//
// # Typed element proxies
//
// A template can use a custom element the page defines (<x-player>) through a
// typed proxy, a struct marked //oneui:element. The template's properties reach
// the element as JavaScript values of their type (change-set protocol 4: a
// boolean, a number, null or text), and [DefineProxy] says how the element's
// events become the proxy's signals. Native windows have no page; there the
// application's element hook supplies the proxy (oneapp.WithElementHook).
//
// # Host interface
//
// An app talks to the page that hosts it through [Fetcher], not net/http, so
// the host decides how a request is authenticated. The default implementation
// calls the function given to boot({ fetch }) and otherwise the browser's
// fetch with credentials included. [GetJSON] and [PostJSON] are the typed
// helpers; tests install a fake with [SetFetcher].
//
// # Threads
//
// A WebAssembly program is single threaded. Callbacks from the page (events,
// timers, element lifecycle) run one at a time; a component and its context
// must only be touched from them.
//
// Only the element, loader and fetch glue needs GOOS=js and GOARCH=wasm; the
// types for parameters, options, errors and the fetcher build everywhere, so
// they can be tested and documented natively.
package browser
