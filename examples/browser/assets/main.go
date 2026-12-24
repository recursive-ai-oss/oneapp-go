// Command assets writes the files a browser page needs next to the built
// program (oneapp-browser.js, oneapp-glue.js, oneui-browser.js, wasm_exec.js)
// into the folder named by its argument.
package main

import (
	"fmt"
	"os"

	"recursiveai.org/go/oneapp/browser"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: assets DIR")
		os.Exit(2)
	}
	if err := browser.WriteAssets(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
