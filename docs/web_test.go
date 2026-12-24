//go:build js && wasm

package docs_test

import (
	"context"
	"log"

	"recursiveai.org/go/oneapp/browser"
	"recursiveai.org/go/oneapp/docs/gallery"
	"recursiveai.org/go/oneapp/router"
	"recursiveai.org/go/oneui"
)

func Example_define() {
	library := &gallery.Library{}
	err := browser.Define("x-shelf", func(*browser.ElementHost) oneui.Component {
		return &gallery.Shelf{Library: library}
	})
	if err != nil {
		log.Fatal(err)
	}
	browser.Run() // the page drives the program from here on
}

func Example_attachRouter() {
	ctx := context.Background()
	var r *router.Router
	detach, err := browser.AttachRouter(r, "/") // address bar and Back button
	if err != nil {
		return
	}
	defer detach()
	type Item struct{ Name string }
	go func() { // never block the page's thread
		items, err := browser.GetJSON[[]Item](ctx, "api/items")
		log.Print(len(items), err)
	}()
}
