package oneapp_test

import (
	"context"
	"fmt"
	"log"

	"recursiveai.org/go/oneapp"
)

func ExampleWindow_SetZoom() {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithSize(800, 600), oneapp.WithHTML("<body>"))
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	w := app.Main()
	if err := w.SetZoom(2); err != nil {
		log.Fatal(err)
	}
	fmt.Println(w.Zoom())
	w.ResetZoom()
	fmt.Println(w.Zoom())
	// Output:
	// 2
	// 1
}
