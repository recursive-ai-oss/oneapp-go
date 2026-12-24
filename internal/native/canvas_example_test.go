package native_test

import (
	"fmt"
	"image/color"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
)

func ExampleDocument_Canvas() {
	page, err := native.New(native.Options{
		HTML: `<canvas id="chart" width="200" height="100"></canvas>`,
		Page: onerender.Options{Width: 400, Height: 300, Scripting: true},
	})
	if err != nil {
		panic(err)
	}
	c, err := page.Canvas("#chart")
	if err != nil {
		panic(err)
	}
	c.SetFillColor(color.NRGBA{B: 255, A: 255})
	c.FillRect(10, 40, 30, 60)
	fmt.Println(c.Width(), c.Height(), c.Image().NRGBAAt(20, 50))
	// Output: 200 100 {0 0 255 255}
}
