package oneapp_test

import (
	"context"
	"fmt"

	"recursiveai.org/go/oneapp"
)

func ExampleWithFetcher() {
	// A real program downloads here, for example with net/http and ctx.
	fetch := func(ctx context.Context, address string) ([]byte, error) {
		return nil, fmt.Errorf("offline: %s", address)
	}
	// The app asks fetch for what its pages name.
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.fetch"),
		oneapp.WithHTML(`<img src="https://example.org/photo.jpg" alt="Photo">`), oneapp.WithFetcher(fetch))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer app.Close()
}
