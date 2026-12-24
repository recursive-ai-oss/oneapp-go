// Command browser is a page of kit components that runs in the browser.
//
// Build the program, write the loader next to it and serve the folder with any
// static file server:
//
//	GOOS=js GOARCH=wasm go build -o site/app.wasm ./examples/browser
//	cp examples/browser/web/index.html site/
//	go run ./examples/browser/assets site
//
// or, from Go, browser.WriteAssets("site").
package main
