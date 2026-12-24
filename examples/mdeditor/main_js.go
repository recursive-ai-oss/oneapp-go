//go:build js && wasm

package main

import (
	"recursiveai.org/go/oneapp/browser"
	"recursiveai.org/go/oneui"
)

func main() {
	err := browser.Define("x-md-demo", func(h *browser.ElementHost) oneui.Component {
		return &Demo{Heading: "Markdown editor"}
	},
		browser.StringParam("heading", func(d *Demo, v string) { d.SetHeading(v) }),
		browser.BoolParam("dark", func(d *Demo, v bool) { d.SetDark(v) }),
	)
	if err != nil {
		panic(err)
	}
	browser.Run()
}
