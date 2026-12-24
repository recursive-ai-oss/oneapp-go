package oneapp_test

import (
	"context"
	"fmt"
	"log"

	"recursiveai.org/go/oneapp"
)

// A window takes files dropped anywhere on it that the page does not take.
func ExampleWindow_OnFilesDropped() {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithHTML(`<body>Drop files here</body>`))
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	remove := app.Main().OnFilesDropped(func(paths []string) { fmt.Println(paths) })
	defer remove()
	fmt.Println(app.Main().CanAcceptDrops(), app.Main().AcceptsDrops())
	// Output: true true
}
