package oneapp_test

import (
	"errors"
	"fmt"
	"log"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/update"
)

func ExampleWithUpdater() {
	u, err := update.New()
	if err != nil && !errors.Is(err, update.ErrNotConfigured) {
		log.Fatal(err)
	}
	opts := []oneapp.Option{oneapp.WithID("org.example.app")}
	if u != nil {
		opts = append(opts, oneapp.WithUpdater(u))
	}
	fmt.Println(len(opts))
	// Output: 1
}

func ExampleWithDocumentHandler() {
	open := oneapp.WithDocumentHandler(func(a *oneapp.App, d oneapp.Document) {
		fmt.Println("open", d.Name)
	})
	// With a single instance, later files reach the running app.
	_ = []oneapp.Option{oneapp.WithSingleInstance(true), open}
}
