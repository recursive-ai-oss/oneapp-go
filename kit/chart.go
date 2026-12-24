package kit

import "recursiveai.org/go/oneui"

// ChartPoint is one bar of a BarChart.
type ChartPoint struct {
	// Label names the point on the axis.
	Label string
	// Value is its height, in the data's own unit.
	Value float64
}

// BarChart draws one bar per point. It is a group named Label, and the data is
// also in a visually hidden table.
type BarChart struct {
	oneui.Base
	// Label names the chart.
	Label string `oneui:"param"`
	// Data are the bars, in order.
	Data []ChartPoint `oneui:"param"`
}

type barRow struct {
	Label, Value, Height string
}

// rows are the bars as shown.
func (c *BarChart) rows() []barRow {
	top := 0.0
	for _, p := range c.Data {
		top = max(top, p.Value)
	}
	out := make([]barRow, len(c.Data))
	for i, p := range c.Data {
		h := 0.0
		if top > 0 && p.Value > 0 {
			h = p.Value / top * 100
		}
		out[i] = barRow{p.Label, num(p.Value), num(h) + "%"}
	}
	return out
}
