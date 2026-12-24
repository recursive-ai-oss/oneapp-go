package oneapp_test

import (
	"context"
	"fmt"
	"log"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

// Calling a method that takes a completion function from a goroutine other
// than the UI's. The channel is buffered because done may run before the call
// returns, and the app's context ends the wait because done is not called once
// the app has ended.
func ExampleApp_OpenURL() {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithHTML("<p>Docs</p>"))
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()

	open := func(address string) error {
		answer := make(chan error, 1)
		app.Post(func() { app.OpenURL(address, func(err error) { answer <- err }) })
		select {
		case err := <-answer:
			return err
		case <-app.Context().Done():
			return oneapp.ErrClosed
		}
	}

	go func() {
		defer app.Quit()
		fmt.Println(open("https://example.org"))
	}()
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
	// Output: <nil>
}

// A whole program: one window, until it is closed.
func ExampleRun() {
	err := oneapp.Run(
		oneapp.WithID("org.example.notes"),
		oneapp.WithTitle("Notes"),
		oneapp.WithSize(640, 480),
		oneapp.WithRoot(func() oneui.Component { return &kit.Card{} }),
	)
	if err != nil {
		log.Fatal(err)
	}
}

func ExampleApp_NewWindow() {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.notes"))
	if err != nil {
		log.Fatal(err)
	}
	defer app.Close()
	if err := app.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	_, err = app.NewWindow(oneapp.WithTitle("Settings"), oneapp.WithSize(480, 360),
		oneapp.WithRoot(func() oneui.Component { return &kit.Card{} }))
	fmt.Println(len(app.Windows()), err)
	// Output: 2 <nil>
}

// Work done on another goroutine comes back with Post.
func ExampleApp_Post() {
	var app *oneapp.App
	var show func(string)
	load := func() {
		go func() {
			text := "loaded" // something slow
			app.Post(func() { show(text) })
		}()
	}
	_ = load
}

// A component notifies and opens a window through its host, which works in a
// native window and, where the browser can, in a page.
func Example_componentHost() {
	saved := func(ctx *oneui.Context) {
		h := host.Of(ctx)
		h.Notify(host.Notification{Title: "Saved", Body: "Your note is safe."}, nil)
		err := h.OpenWindow(host.Window{Title: "Saved notes", Root: func() oneui.Component { return &kit.Card{} }})
		if err != nil {
			log.Print(err)
		}
	}
	_ = saved
}
