package oneapp_test

import (
	"context"
	"fmt"
	"time"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneui"
)

// A headless app renders its root component off screen. The window's pixels can
// be captured for a test or a screenshot.
func Example() {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.hello"), oneapp.WithSize(320, 200),
		oneapp.WithRoot(func() oneui.Component { return &hello{} }))
	if err != nil {
		fmt.Println(err)
		return
	}
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Start(ctx); err != nil {
		fmt.Println(err)
		return
	}
	// Step runs the loop until it has nothing to do, so the first frame is drawn.
	if _, err := app.Step(ctx, 200*time.Millisecond); err != nil {
		fmt.Println(err)
		return
	}
	img, err := app.Main().Capture(oneapp.CaptureWindow)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(img.Bounds().Dx(), img.Bounds().Dy())
	// Output: 320 200
}
