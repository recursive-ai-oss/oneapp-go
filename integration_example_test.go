package oneapp_test

import (
	"context"
	"fmt"
	"recursiveai.org/go/oneapp/internal/inspect"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/router"
)

// A link that opens the app moves its router, and a headless app records what
// it was asked to open instead of starting a browser.
func Example_integration() {
	r, _ := router.New(router.Route{Name: "home", Pattern: "/"}, router.Route{Name: "note", Pattern: "/note/{id}"})
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.notes"), oneapp.WithRouter(r), oneapp.WithURLSchemes("notes"))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer app.Close()
	app.OnURLOpened(func(u string) {
		fmt.Println(u, r.Current().Name, r.Current().Params["id"])
		app.OpenURL("https://example.com/help", nil)
		fmt.Println(inspect.OpenedURLs(app))
		app.Quit()
	})
	app.DeliverURL("notes:/note/7")
	app.Run(context.Background())
	// Output:
	// notes:/note/7 note 7
	// [https://example.com/help]
}
