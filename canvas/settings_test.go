package canvas_test

import (
	"fmt"
	"image/color"

	"recursiveai.org/go/oneapp/canvas"
)

func ExampleContext_Settings() {
	c := canvas.New(10, 10, canvas.WithSettings(canvas.Settings{Opaque: true, WillReadFrequently: true}))
	s := c.Settings()
	fmt.Println(s.Opaque, s.ColorSpace, s.WillReadFrequently, c.Image().NRGBAAt(0, 0))
	// Output: true srgb true {0 0 0 255}
}

func ExampleGradient_Stops() {
	g := canvas.NewConicGradient(1, 2, 3)
	_ = g.AddColorStop(1, color.White)
	_ = g.AddColorStop(0, color.Black)
	fmt.Println(g.Kind(), g.Parameters(), g.Stops())
	// Output: conic [1 2 3] [{1 {255 255 255 255}} {0 {0 0 0 255}}]
}
