//go:build js && wasm

package browser

import (
	"syscall/js"

	"recursiveai.org/go/oneapp/internal/hostclip"
)

// The page's clipboard is what text components copy to and paste from in a
// browser. The asynchronous Clipboard API (W3C Clipboard APIs, "navigator.clipboard")
// answers only in a secure context and, for reading, after the user allowed it;
// when it refuses, paste does nothing and copy keeps the in-process text, so a
// component never fails because the page denied the clipboard.
func init() {
	hostclip.Set(readClipboard, writeClipboard)
}

func clipboard() js.Value {
	nav := js.Global().Get("navigator")
	if !nav.Truthy() {
		return js.Undefined()
	}
	return nav.Get("clipboard")
}

func readClipboard(fn func(string)) {
	c := clipboard()
	if !c.Truthy() || c.Get("readText").Type() != js.TypeFunction {
		return
	}
	var ok, fail js.Func
	release := func() { ok.Release(); fail.Release() }
	ok = js.FuncOf(func(_ js.Value, a []js.Value) any {
		defer release()
		if len(a) > 0 && a[0].Type() == js.TypeString {
			fn(a[0].String())
		}
		return nil
	})
	fail = js.FuncOf(func(js.Value, []js.Value) any { release(); return nil })
	c.Call("readText").Call("then", ok, fail)
}

func writeClipboard(s string) {
	c := clipboard()
	if !c.Truthy() || c.Get("writeText").Type() != js.TypeFunction {
		return
	}
	var fail js.Func
	fail = js.FuncOf(func(js.Value, []js.Value) any { fail.Release(); return nil })
	c.Call("writeText", s).Call("catch", fail)
}
