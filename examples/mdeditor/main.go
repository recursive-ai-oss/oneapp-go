//go:build !(js && wasm)

package main

import (
	"fmt"
	"os"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneui"
)

func main() {
	err := oneapp.Run(
		oneapp.WithID("org.oneapp.mdeditor"),
		oneapp.WithTitle("Markdown editor"),
		oneapp.WithSize(1100, 720),
		oneapp.WithRoot(func() oneui.Component { return &Demo{Heading: "Markdown editor"} }),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mdeditor:", err)
		os.Exit(1)
	}
}
