package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneapp/locale"
	"time"
)

// CalendarMode selects what a [Calendar] picks.
type CalendarMode int

// The calendar modes.
const (
	// CalendarSingle picks one date.
	CalendarSingle CalendarMode = iota
	// CalendarRange picks a range: the first click starts it, the second
	// completes it (a click before the start swaps them), a third starts over.
	CalendarRange
)

// Date returns the calendar day year-month-day as a time at midnight UTC, the
// form every date in this package takes. Calendars have no time zone: only
// the year, month and day of a time are used.
func Date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// dayOf drops the time of day and the zone.
func dayOf(t time.Time) time.Time { return Date(t.Year(), t.Month(), t.Day()) }

func dayKey(t time.Time) int { return t.Year()*10000 + int(t.Month())*100 + t.Day() }

func monthStart(t time.Time) time.Time { return Date(t.Year(), t.Month(), 1) }

func addDays(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }

// addMonths moves by whole months, keeping the day when the month has it and
// otherwise stopping at the month's last day.
func addMonths(t time.Time, n int) time.Time {
	first := monthStart(t).AddDate(0, n, 0)
	last := first.AddDate(0, 1, -1).Day()
	return Date(first.Year(), first.Month(), min(t.Day(), last))
}

// CalendarModel is the state of a [Calendar] and of a [DatePicker]: the
// selection, the month on show, the day the keys are on and the limits. The
// app creates one and passes it as the component's Model.
//
// A CalendarModel is used from the goroutine that owns the oneui context the
// calendar is mounted in.
type CalendarModel struct {
	// Overlay is the open state of a DatePicker's panel.
	Overlay
	// Mode is what the calendar picks; set it before the model is used.
	Mode CalendarMode
	// Today is the day marked as today. The zero value means the current
	// day; set it to pin the calendar, for a screenshot or a test.
	Today time.Time
	// Min and Max, when not zero, bound the days that can be picked.
	Min, Max time.Time
	// Unavailable, when set, reports days that cannot be picked. Such a day
	// is dimmed, ignores clicks and Enter, and stays in the arrow keys' path.
	Unavailable func(day time.Time) bool
	// Months is how many months show side by side, 1 to 3 (default 1).
	Months int
	// Culture names the months and days, orders the week and writes the
	// dates, such as locale.CultureFor("de"). The zero value is English with
	// weeks that start on Sunday. Set it before the model is used.
	Culture locale.Culture

	value      time.Time
	rangeStart time.Time
	rangeEnd   time.Time
	month      time.Time
	focus      time.Time

	onChange listen.List[func()]
}

// NewCalendarModel returns a model that picks one date.
func NewCalendarModel() *CalendarModel { return &CalendarModel{} }

// NewRangeModel returns a model that picks a range of dates.
func NewRangeModel() *CalendarModel { return &CalendarModel{Mode: CalendarRange} }

// Value returns the picked date of a single-date model, and whether there is
// one.
func (m *CalendarModel) Value() (time.Time, bool) { return m.value, !m.value.IsZero() }

// SetValue picks a date (the zero time clears it) and shows its month.
func (m *CalendarModel) SetValue(d time.Time) {
	if !d.IsZero() {
		d = dayOf(d)
		m.month, m.focus = monthStart(d), d
	}
	m.value = d
	m.changed()
}

// Range returns the start and end of a range model; end is the zero time
// while the range is open (only the first click made).
func (m *CalendarModel) Range() (start, end time.Time) { return m.rangeStart, m.rangeEnd }

// SetRange sets both ends; the earlier one becomes the start.
func (m *CalendarModel) SetRange(a, b time.Time) {
	if !a.IsZero() && !b.IsZero() && b.Before(a) {
		a, b = b, a
	}
	if !a.IsZero() {
		a = dayOf(a)
		m.month, m.focus = monthStart(a), a
	}
	if !b.IsZero() {
		b = dayOf(b)
	}
	m.rangeStart, m.rangeEnd = a, b
	m.changed()
}

// Clear removes the selection.
func (m *CalendarModel) Clear() {
	m.value, m.rangeStart, m.rangeEnd = time.Time{}, time.Time{}, time.Time{}
	m.changed()
}

// Month returns the first month on show (the first of the month).
func (m *CalendarModel) Month() time.Time {
	if m.month.IsZero() {
		switch {
		case !m.value.IsZero():
			return monthStart(m.value)
		case !m.rangeStart.IsZero():
			return monthStart(m.rangeStart)
		}
		return monthStart(m.today())
	}
	return m.month
}

// SetMonth shows the month containing d first.
func (m *CalendarModel) SetMonth(d time.Time) {
	m.month = monthStart(d)
	m.poke()
}

// Focus returns the day the keys are on.
func (m *CalendarModel) Focus() time.Time {
	if !m.focus.IsZero() {
		return m.focus
	}
	switch {
	case !m.value.IsZero():
		return m.value
	case !m.rangeStart.IsZero():
		return m.rangeStart
	}
	t := m.today()
	first := m.Month()
	if t.Before(first) || !t.Before(first.AddDate(0, m.monthCount(), 0)) {
		return first
	}
	return t
}

func (m *CalendarModel) today() time.Time {
	if m.Today.IsZero() {
		return dayOf(time.Now())
	}
	return dayOf(m.Today)
}

func (m *CalendarModel) monthCount() int {
	switch {
	case m.Months < 1:
		return 1
	case m.Months > 3:
		return 3
	}
	return m.Months
}

// IsUnavailable reports whether a day cannot be picked.
func (m *CalendarModel) IsUnavailable(d time.Time) bool {
	if !m.Min.IsZero() && d.Before(dayOf(m.Min)) {
		return true
	}
	if !m.Max.IsZero() && d.After(dayOf(m.Max)) {
		return true
	}
	return m.Unavailable != nil && m.Unavailable(d)
}

// monthAvailable reports whether any day of the month starting at first can
// be picked, judged by the limits (not by Unavailable).
func (m *CalendarModel) monthAvailable(first time.Time) bool {
	last := first.AddDate(0, 1, -1)
	if !m.Min.IsZero() && last.Before(dayOf(m.Min)) {
		return false
	}
	if !m.Max.IsZero() && first.After(dayOf(m.Max)) {
		return false
	}
	return true
}

func (m *CalendarModel) changed() {
	m.poke()
	for f := range m.onChange.All() {
		f()
	}
}

// pick applies a click or Enter on a day. It reports whether the selection
// is complete (a date picker closes then).
func (m *CalendarModel) pick(d time.Time) (done bool) {
	if m.IsUnavailable(d) {
		return false
	}
	m.focus = d
	if m.Mode == CalendarRange {
		switch {
		case !m.rangeStart.IsZero() && m.rangeEnd.IsZero():
			if d.Before(m.rangeStart) {
				m.rangeStart, m.rangeEnd = d, m.rangeStart
			} else {
				m.rangeEnd = d
			}
			m.changed()
			return true
		default:
			m.rangeStart, m.rangeEnd = d, time.Time{}
			m.changed()
			return false
		}
	}
	m.value = d
	m.changed()
	return true
}

// moveFocus moves the key position and, when it leaves the months on show,
// shows its month.
func (m *CalendarModel) moveFocus(d time.Time) {
	m.focus = d
	first := m.Month()
	n := m.monthCount()
	switch {
	case d.Before(first):
		m.month = monthStart(d)
	case !d.Before(first.AddDate(0, n, 0)):
		m.month = monthStart(d).AddDate(0, -(n - 1), 0)
	}
	m.poke()
}

// shift shows another month (n months later; negative for earlier), keeping
// the key position inside the months on show.
func (m *CalendarModel) shift(n int) {
	m.month = m.Month().AddDate(0, n, 0)
	f := m.Focus()
	first := m.month
	if f.Before(first) || !f.Before(first.AddDate(0, m.monthCount(), 0)) {
		m.focus = addMonths(f, n)
	}
	m.poke()
}

// dayPicked closes a date picker's panel after a complete pick.
func (m *CalendarModel) dayPicked() {
	if m.IsOpen() {
		m.Hide()
	}
}

// OnChange calls fn after the user changes the selection (and after
// SetValue and SetRange).
// The returned function removes the listener.
func (m *CalendarModel) OnChange(fn func()) (remove func()) { return m.onChange.Add(fn) }

// OnOpenChange calls fn with true when the picker's panel opens and false when it closes.
// The returned function removes the listener.
func (m *CalendarModel) OnOpenChange(fn func(open bool)) (remove func()) {
	was := m.IsOpen()
	return m.Overlay.OnChange(func() {
		if now := m.IsOpen(); now != was {
			was = now
			fn(now)
		}
	})
}
