package kit

import (
	"math"
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
)

// ChartSeries is one series of a Chart.
type ChartSeries struct {
	// Name is shown in the legend, the tooltip and the table.
	Name string
	// Values has one value per category.
	Values []float64
	// Color is a CSS colour; empty takes the next of the chart tokens.
	Color string
	// Colors colour the slices of a pie or donut.
	Colors []string
}

// Chart is an area, bar, line, pie or donut chart drawn as SVG. The data is
// also in a visually hidden table. At most 500 categories and 16 series are
// drawn.
type Chart struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Kind is "" or "area", "bar", "line", "pie" or "donut".
	Kind ChartKind `oneui:"param"`
	// Caption names the chart.
	Caption string `oneui:"param"`
	// Categories name the positions along the horizontal axis.
	Categories []string `oneui:"param"`
	// Series are the values drawn; a pie or donut draws the first.
	Series []ChartSeries `oneui:"param"`
	// Stacked stacks bars and areas.
	Stacked bool `oneui:"param"`
	// Curve is "" or "smooth", "linear" or "step".
	Curve ChartCurve `oneui:"param"`
	// Dots marks each value of a line or area.
	Dots bool `oneui:"param"`
	// HideGrid, HideAxis and HideTooltip remove those parts.
	HideGrid bool `oneui:"param"`
	// HideAxis removes the axis labels.
	HideAxis bool `oneui:"param"`
	// HideTooltip stops the tooltip under the pointer.
	HideTooltip bool `oneui:"param"`
	// ShowLegend adds the series' names under the plot.
	ShowLegend bool `oneui:"param"`
	// CenterValue and CenterLabel are written in a donut's middle.
	CenterValue string `oneui:"param"`
	// CenterLabel is written under CenterValue.
	CenterLabel string `oneui:"param"`
	// ValuePrefix and ValueSuffix are written around each value.
	ValuePrefix string `oneui:"param"`
	// ValueSuffix follows each value.
	ValueSuffix string `oneui:"param"`
	// Width and Height are the plot's size in pixels; zero means 320 by 160.
	Width int `oneui:"param"`
	// Height is the plot's height in pixels.
	Height int `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Plot oneui.ElementRef
	tip  int // the category under the pointer plus one
}

type chartShape struct {
	I                               int
	D, Fill, Stroke, Width, Opacity string
}

type chartText struct {
	I                   int
	Text, Color, Series string
}

type chartRow struct {
	I     int
	Name  string
	Cells []chartText
}

const (
	maxCategories = 500
	maxSeries     = 16
)

func (c *Chart) size() (float64, float64) {
	w, h := c.Width, c.Height
	if w <= 0 {
		w = 320
	}
	if h <= 0 {
		h = 160
	}
	return float64(min(w, 4096)), float64(min(h, 4096))
}

// plotWidth is the svg's width.
func (c *Chart) plotWidth() string { w, _ := c.size(); return num(w) }

// plotHeight is the svg's height.
func (c *Chart) plotHeight() string { _, h := c.size(); return num(h) }

// viewBox is the svg's coordinate system.
func (c *Chart) viewBox() string { return "0 0 " + c.plotWidth() + " " + c.plotHeight() }

// cssWidth is left to the content.
func (c *Chart) cssWidth() string { return "" }

func (c *Chart) categories() []string  { return c.Categories[:min(len(c.Categories), maxCategories)] }
func (c *Chart) series() []ChartSeries { return c.Series[:min(len(c.Series), maxSeries)] }

func (c *Chart) round() bool { return c.Kind == "pie" || c.Kind == "donut" }

func (c *Chart) format(v float64) string {
	return c.ValuePrefix + num(v) + c.ValueSuffix
}

func (s *ChartSeries) at(i int) float64 {
	if i >= len(s.Values) || math.IsNaN(s.Values[i]) || math.IsInf(s.Values[i], 0) {
		return 0
	}
	return math.Max(0, s.Values[i])
}

func token(i int) string { return "var(--chart-" + strconv.Itoa(i%5+1) + ")" }

func (c *Chart) color(s, i int) string {
	sr := c.series()[s]
	switch {
	case c.round() && i < len(sr.Colors):
		return sr.Colors[i]
	case c.round():
		return token(i)
	case sr.Color != "":
		return sr.Color
	}
	return token(s)
}

// high is the value at the top of the axis: a round number at or above the data.
func (c *Chart) high() float64 {
	top := 0.0
	for i := range c.categories() {
		sum := 0.0
		for _, s := range c.series() {
			if c.Stacked {
				sum += s.at(i)
			} else {
				sum = math.Max(sum, s.at(i))
			}
		}
		top = math.Max(top, sum)
	}
	if top <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(top)))
	for _, m := range []float64{1, 2, 4, 5, 10} {
		if m*p >= top {
			return m * p
		}
	}
	return top
}

// showsAxis reports whether the value labels are drawn.
func (c *Chart) showsAxis() bool { return !c.HideAxis && !c.round() }

// showsTicks reports whether the category labels are drawn.
func (c *Chart) showsTicks() bool { return c.showsAxis() }

// yTicks are the value labels, top first.
func (c *Chart) yTicks() []chartText {
	var out []chartText
	for i := 4; i >= 0; i-- {
		out = append(out, chartText{I: i, Text: c.format(c.high()*float64(i)/4) + " "})
	}
	return out
}

// xTicks are the category labels.
func (c *Chart) xTicks() []chartText {
	var out []chartText
	for i, n := range c.categories() {
		out = append(out, chartText{I: i, Text: n})
	}
	return out
}

// legend lists the series, or a pie's categories.
func (c *Chart) legend() []chartText {
	var out []chartText
	if c.round() && len(c.series()) > 0 {
		for i, n := range c.categories() {
			out = append(out, chartText{I: i, Text: n, Series: c.series()[0].Name, Color: c.color(0, i)})
		}
		return out
	}
	for i, s := range c.series() {
		out = append(out, chartText{I: i, Text: s.Name, Series: s.Name, Color: c.color(i, 0)})
	}
	return out
}

// table is the data as rows of text.
func (c *Chart) table() []chartRow {
	var out []chartRow
	for i, n := range c.categories() {
		r := chartRow{I: i, Name: n}
		for j, s := range c.series() {
			r.Cells = append(r.Cells, chartText{I: j, Text: c.format(s.at(i))})
		}
		out = append(out, r)
	}
	return out
}

func xy(x, y float64) string {
	return strconv.FormatFloat(x, 'f', 2, 64) + " " + strconv.FormatFloat(y, 'f', 2, 64)
}

// line is the path through the points, without the leading move.
func (c *Chart) line(x, y []float64) string {
	var b strings.Builder
	for i := 1; i < len(x); i++ {
		switch c.Curve {
		case "linear":
			b.WriteString(" L" + xy(x[i], y[i]))
		case "step":
			m := (x[i-1] + x[i]) / 2
			b.WriteString(" L" + xy(m, y[i-1]) + " L" + xy(m, y[i]) + " L" + xy(x[i], y[i]))
		default:
			m := (x[i-1] + x[i]) / 2
			b.WriteString(" C" + xy(m, y[i-1]) + " " + xy(m, y[i]) + " " + xy(x[i], y[i]))
		}
	}
	return b.String()
}

// shapes are the paths of the plot.
func (c *Chart) shapes() []chartShape {
	var out []chartShape
	add := func(d, fill, stroke, width, opacity string) {
		out = append(out, chartShape{I: len(out), D: d, Fill: fill, Stroke: stroke, Width: width, Opacity: opacity})
	}
	w, h := c.size()
	n := len(c.categories())
	if n == 0 || len(c.series()) == 0 {
		return out
	}
	if c.round() {
		c.slices(add, w, h)
		return out
	}
	if !c.HideGrid {
		for i := 0; i <= 4; i++ {
			y := math.Min(math.Floor(h*float64(i)/4)+0.5, h-0.5)
			// The grid takes the svg element's colour, the border token.
			add("M"+xy(0, y)+" L"+xy(w, y), "none", "currentColor", "1", "1")
		}
	}
	high, slot := c.high(), w/float64(n)
	base := make([]float64, n)
	for j, s := range c.series() {
		color := c.color(j, 0)
		if c.Kind == "bar" {
			group := slot * 0.8
			bw, off := group/float64(len(c.series())), float64(j)
			if c.Stacked {
				bw, off = group, 0
			}
			for i := range n {
				v := s.at(i)
				x := slot*float64(i) + slot*0.1 + bw*off
				y1 := h - base[i]/high*h
				y0 := y1 - v/high*h
				add("M"+xy(x, y1)+" L"+xy(x, y0)+" L"+xy(x+bw, y0)+" L"+xy(x+bw, y1)+" Z", color, "none", "0", "1")
				if c.Stacked {
					base[i] += v
				}
			}
			continue
		}
		x, y, low := make([]float64, n), make([]float64, n), make([]float64, n)
		for i := range n {
			x[i] = slot * (float64(i) + 0.5)
			low[i] = h - base[i]/high*h
			y[i] = low[i] - s.at(i)/high*h
			if c.Stacked {
				base[i] += s.at(i)
			}
		}
		top := "M" + xy(x[0], y[0]) + c.line(x, y)
		if c.Kind != "line" {
			d := top
			for i := n - 1; i >= 0; i-- {
				d += " L" + xy(x[i], low[i])
			}
			add(d+" Z", color, "none", "0", "0.4")
		}
		add(top, "none", color, "2", "1")
		if c.Dots {
			for i := range n {
				add(circle(x[i], y[i], 4), color, "none", "0", "1")
			}
		}
	}
	return out
}

func circle(x, y, r float64) string {
	a := " A" + xy(r, r) + " 0 1 1 "
	return "M" + xy(x-r, y) + a + xy(x+r, y) + a + xy(x-r, y) + " Z"
}

func (c *Chart) slices(add func(d, fill, stroke, width, opacity string), w, h float64) {
	s := c.series()[0]
	total := 0.0
	for i := range c.categories() {
		total += s.at(i)
	}
	if total <= 0 {
		return
	}
	cx, cy, r := w/2, h/2, math.Min(w, h)/2-2
	inner := 0.0
	if c.Kind == "donut" {
		inner = r * 0.6
	}
	at := -math.Pi / 2
	pt := func(rad, a float64) string { return xy(cx+rad*math.Cos(a), cy+rad*math.Sin(a)) }
	for i := range c.categories() {
		sweep := s.at(i) / total * 2 * math.Pi
		if sweep <= 0 {
			continue
		}
		// An arc cannot end where it starts, so a whole circle stops short.
		sweep = math.Min(sweep, 2*math.Pi-0.001)
		large := "0"
		if sweep > math.Pi {
			large = "1"
		}
		d := "M" + pt(r, at) + " A" + xy(r, r) + " 0 " + large + " 1 " + pt(r, at+sweep)
		if inner > 0 {
			d += " L" + pt(inner, at+sweep) + " A" + xy(inner, inner) + " 0 " + large + " 0 " + pt(inner, at)
		} else {
			d += " L" + xy(cx, cy)
		}
		add(d+" Z", c.color(0, i), "none", "0", "1")
		at += sweep
	}
}

// hasCenter reports whether a donut has text in its middle.
func (c *Chart) hasCenter() bool { return c.CenterValue != "" || c.CenterLabel != "" }

// tipped reports whether the tooltip is shown.
func (c *Chart) tipped() bool {
	return !c.HideTooltip && c.tip > 0 && c.tip <= len(c.categories())
}

// tipName is the category under the pointer.
func (c *Chart) tipName() string {
	if !c.tipped() {
		return ""
	}
	return c.categories()[c.tip-1] + " "
}

// tipRows are each series' value there.
func (c *Chart) tipRows() []chartText {
	if !c.tipped() {
		return nil
	}
	var out []chartText
	for j, s := range c.series() {
		out = append(out, chartText{I: j, Text: s.Name + " " + c.format(s.at(c.tip-1)) + " "})
	}
	return out
}

func (c *Chart) show(tip int) {
	if tip != c.tip {
		c.tip = tip
		c.InvalidateAll()
	}
}

func (c *Chart) point(e *oneui.Event) {
	r, ok, err := c.Plot.Rect()
	n := len(c.categories())
	if err != nil || !ok || r.W <= 0 || n == 0 || c.HideTooltip {
		return
	}
	c.show(max(0, min(n-1, int((e.ClientX-r.X)/r.W*float64(n)))) + 1)
}

func (c *Chart) leave() { c.show(0) }
