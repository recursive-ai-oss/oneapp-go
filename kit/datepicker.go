package kit

import (
	"time"

	"recursiveai.org/go/oneapp/locale"
	"recursiveai.org/go/oneui"
)

// DatePicker is an outline button that shows the chosen date and opens a
// [Popover] holding a [Calendar]. Its state is a [CalendarModel], whose
// Overlay is the panel's open state.
//
// The button has aria-haspopup "dialog" and aria-expanded; the panel is a
// non-modal dialog that opens with focus on the chosen day (else today),
// closes on Escape or a press outside and returns focus to the button, and for
// one date closes when a date is picked (a range stays open until both ends
// are picked).
type DatePicker struct {
	oneui.Base
	// Model is the *CalendarModel.
	Model *CalendarModel `oneui:"param"`
	// Placeholder is shown while nothing is chosen; the default is "Pick a
	// date".
	Placeholder string `oneui:"param"`
	// Format is a time.Format layout for the date; without one the model's
	// Culture writes it, "January 2, 2006" in English. A range shows its two
	// dates joined by " - ".
	Format string `oneui:"param"`
	// Width is the button's CSS width.
	Width string `oneui:"param"`
	// TriggerID is the button's element id; Label the panel's accessible name.
	TriggerID string `oneui:"param"`
	Label     string `oneui:"param"`
	// Disabled blocks the button.
	Disabled bool `oneui:"param"`

	// Shown, Expanded and NoValue mirror the model for the bindings.
	shown    string
	expanded string
	noValue  bool

	own *CalendarModel
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

func (d *DatePicker) model() *CalendarModel {
	if d.Model != nil {
		return d.Model
	}
	if d.own == nil {
		d.own = NewCalendarModel()
	}
	return d.own
}

// popModel is the open state the inner popover follows.
func (d *DatePicker) popModel() *Overlay { return &d.model().Overlay }

// OnMounted follows the model.
func (d *DatePicker) OnMounted() {
	m := d.model()
	d.AtDispose(m.Overlay.OnChange(d.sync))
	d.sync()
}

func (d *DatePicker) sync() {
	m := d.model()
	setState(&d.Base, &d.expanded, boolStr(m.IsOpen()))
	layout := d.Format
	// Without a layout the culture writes the date: the long form for one day,
	// the short one for each end of a range. English keeps the long form.
	style := locale.DateLong
	if m.Mode == CalendarRange && m.Culture != (locale.Culture{}) {
		style = locale.DateShort
	}
	write := func(t time.Time) string {
		if layout != "" {
			return t.Format(layout)
		}
		return m.Culture.Date(t, style)
	}
	var s string
	if m.Mode == CalendarRange {
		a, b := m.Range()
		switch {
		case a.IsZero():
		case b.IsZero():
			s = write(a) + " - …"
		default:
			s = write(a) + " - " + write(b)
		}
	} else if v, ok := m.Value(); ok {
		s = write(v)
	}
	if s == "" {
		s = d.Placeholder
		if s == "" {
			s = "Pick a date"
		}
		setState(&d.Base, &d.noValue, true)
	} else {
		setState(&d.Base, &d.noValue, false)
	}
	setState(&d.Base, &d.shown, s)
}

func (d *DatePicker) openChange(open bool) {
	if d.OnOpenChange != nil {
		d.OnOpenChange(open)
	}
}

func (d *DatePicker) chosenText() string { return d.shown }

func (d *DatePicker) expandedAttr() string { return d.expanded }

func (d *DatePicker) isEmpty() bool { return d.noValue }
