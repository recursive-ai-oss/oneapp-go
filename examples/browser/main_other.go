//go:build !(js && wasm)

package main

import (
	"fmt"
	"os"
)

// The program is a WebAssembly module for a page; see the package comment for how to build and serve it.
func main() {
	fmt.Fprintln(os.Stderr, "build with GOOS=js GOARCH=wasm and load it from a page; see the package documentation")
	os.Exit(2)
}
