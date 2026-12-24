package docs_test

import (
	"image/color"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/canvas"
)

// drawChart is the drawing of the canvas page.
func drawChart(page oneapp.Page) error {
	c, err := page.Canvas("#chart")
	if err != nil {
		return err
	}
	g := canvas.NewLinearGradient(0, 0, 0, 120)
	if err := g.AddColorStop(0, color.NRGBA{37, 99, 235, 255}); err != nil {
		return err
	}
	if err := g.AddColorStop(1, color.NRGBA{147, 197, 253, 255}); err != nil {
		return err
	}
	c.SetFillStyle(g)
	c.FillRect(10, 40, 24, 70)
	if err := c.SetFont("12px sans-serif"); err != nil {
		return err
	}
	c.FillText("sales", 10, 14)
	return nil
}

var _ = drawChart
