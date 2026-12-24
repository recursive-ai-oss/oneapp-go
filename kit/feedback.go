package kit

import (
	"math"

	"recursiveai.org/go/oneui"
)

// Breadcrumb is the trail to the current page: a nav holding a list, the
// last entry marked aria-current=page.
type Breadcrumb struct {
	oneui.Base
	// Items are the steps, the current page last.
	Items []string `oneui:"param"`
	// Label names the nav element; empty means "breadcrumb".
	Label string `oneui:"param"`
}

type crumbRow struct {
	Text string
	Last bool
}

// rows are the steps as shown.
func (b *Breadcrumb) rows() []crumbRow {
	out := make([]crumbRow, len(b.Items))
	for i, s := range b.Items {
		out[i] = crumbRow{s, i == len(b.Items)-1}
	}
	return out
}

// Alert is a message the reader should notice: role=alert.
type Alert struct {
	oneui.Base
	// Title heads the message; the content is the default slot.
	Title string `oneui:"param"`
	// Variant is "" or "default", or "destructive".
	Variant AlertVariant `oneui:"param"`
}

// Progress is a bar filled to Value percent: role=progressbar.
type Progress struct {
	oneui.Base
	// ID is the bar's element id.
	ID string `oneui:"param"`
	// Value is 0 to 100.
	Value float64 `oneui:"param"`
	// Max is the value of a full bar; zero means 100.
	Max float64 `oneui:"param"`
	// Indeterminate hides the value of work of unknown length.
	Indeterminate bool `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
}

func (p *Progress) high() float64 {
	if p.Max > 0 {
		return p.Max
	}
	return 100
}

func (p *Progress) value() float64 { return math.Max(0, math.Min(p.Value, p.high())) }

// highAttr is the aria-valuemax attribute.
func (p *Progress) highAttr() string { return num(p.high()) }

// now is the aria-valuenow attribute, absent while indeterminate.
func (p *Progress) now() string {
	if p.Indeterminate {
		return ""
	}
	return num(p.value())
}

// width is the bar's width.
func (p *Progress) width() string {
	if p.Indeterminate {
		return "100%"
	}
	return num(p.value()/p.high()*100) + "%"
}

// name is the nav element's accessible name.
func (b *Breadcrumb) name() string {
	if b.Label == "" {
		return "breadcrumb"
	}
	return b.Label
}

// classes is the element's class list.
func (a *Alert) classes() string {
	if a.Variant == "destructive" {
		return "alert destructive"
	}
	return "alert"
}
