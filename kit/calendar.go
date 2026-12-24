package kit

import (
	"time"

	"recursiveai.org/go/oneapp/locale"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// calDay is one day cell as the Calendar's template sees it.
type calDay struct {
	Key        int
	Num        string
	Label      string
	Selected   bool
	RangeStart bool
	RangeEnd   bool
	RangeMid   bool
	Today      bool
	Outside    bool
	Unavail    bool
	Roving     bool
	// Pressed is aria-selected's value, "true" or "false".
	Pressed string
	// Disabled is aria-disabled's value, "true" or empty.
	Disabled string
	// Current is aria-current's value, "date" or empty.
	Current string
	// Tab is the tabindex attribute.
	Tab string
}

// calWeek is a row of seven days.
type calWeek struct {
	Key  int
	Days []calDay
}

// calMonth is one month on show.
type calMonth struct {
	Key      int
	Title    string
	Weeks    []calWeek
	ShowPrev bool
	ShowNext bool
	// PrevOff and NextOff are aria-disabled for the paging buttons.
	PrevOff string
	NextOff string
}

// calHead is a weekday heading.
type calHead struct {
	Key  int
	Text string
	Full string
}

// Calendar is a month grid in shadcn/ui's Calendar look. Its state is a
// [CalendarModel], passed as Model.
//
// The grid is role "grid" named by its month, with rows, column headers and
// "gridcell" cells whose aria-selected is true for the selected day (every day
// of a range); each cell holds a button named by the date, and today has
// aria-current "date". One day has tabindex 0: the one the keys are on, else
// the selection, else today, else the first of the month. The arrow keys move a
// day or a week, Home and End go to the first and last day of the week, Page
// Up and Page Down a month (with Shift a year); moving past the month on show
// shows the next. Enter and Space pick the focused day. An unavailable day
// stays in the key path with aria-disabled and ignores picks. Names, the first
// day of the week and the digits follow [CalendarModel.Culture].
type Calendar struct {
	oneui.Base
	// Model is the *CalendarModel.
	Model *CalendarModel `oneui:"param"`
	// ID is the element id of the calendar's root.
	ID string `oneui:"param"`
	// Bordered adds the border, radius and background of a stand-alone
	// calendar; leave it off inside a popover.
	Bordered bool `oneui:"param"`
	// AutoFocus moves focus to the day the keys are on when the calendar
	// appears, for a calendar in a popover.
	AutoFocus bool `oneui:"param"`

	// months and Heads are what is on show.
	months []calMonth
	heads  []calHead

	// Set by the template, which binds the element; do not set it.
	Roving oneui.ElementRef
	own    *CalendarModel
}

func (c *Calendar) model() *CalendarModel {
	if c.Model != nil {
		return c.Model
	}
	if c.own == nil {
		c.own = NewCalendarModel()
	}
	return c.own
}

// OnMounted follows the model.
func (c *Calendar) OnMounted() {
	m := c.model()
	c.AtDispose(m.Overlay.OnChange(c.sync))
	c.sync()
	if c.AutoFocus {
		c.Context().AfterCommit(c.focusRoving)
	}
}

func (c *Calendar) sync() {
	culture := c.model().Culture
	heads := make([]calHead, 7)
	for i := range heads {
		day := (culture.FirstWeekday() + time.Weekday(i)) % 7
		heads[i] = calHead{Key: i, Text: culture.ShortWeekday(day), Full: culture.WeekdayName(day)}
	}
	c.heads = heads
	c.months = buildMonths(c.model())
	c.InvalidateAll()
}

// buildMonths lays out the months on show.
func buildMonths(m *CalendarModel) []calMonth {
	first := m.Month()
	n := m.monthCount()
	today := dayKey(m.today())
	focus := m.Focus()
	fk := dayKey(focus)
	// The roving day must be on show; fall back to the first day of the
	// first month.
	rovingOnShow := !focus.Before(first) && focus.Before(first.AddDate(0, n, 0))
	rs, re := m.rangeStart, m.rangeEnd
	out := make([]calMonth, n)
	for i := 0; i < n; i++ {
		ms := first.AddDate(0, i, 0)
		cm := calMonth{Key: dayKey(ms), Title: m.Culture.Date(ms, locale.DateMonthYear), ShowPrev: i == 0, ShowNext: i == n-1}
		if !m.monthAvailable(ms.AddDate(0, -1, 0)) {
			cm.PrevOff = "true"
		}
		if !m.monthAvailable(ms.AddDate(0, 1, 0)) {
			cm.NextOff = "true"
		}
		start := addDays(ms, -weekColumn(m.Culture, ms))
		for w := 0; w < 6; w++ {
			week := calWeek{Key: dayKey(addDays(start, w*7))}
			for d := 0; d < 7; d++ {
				day := addDays(start, w*7+d)
				k := dayKey(day)
				cd := calDay{Key: k, Num: m.Culture.Number(float64(day.Day()), 0), Label: m.Culture.Date(day, locale.DateFull), Outside: day.Month() != ms.Month(), Today: k == today}
				cd.Unavail = m.IsUnavailable(day)
				if m.Mode == CalendarRange {
					if !rs.IsZero() {
						cd.RangeStart = k == dayKey(rs)
						cd.RangeEnd = !re.IsZero() && k == dayKey(re)
						cd.RangeMid = !re.IsZero() && day.After(rs) && day.Before(re)
					}
					cd.Selected = cd.RangeStart || cd.RangeEnd || cd.RangeMid
				} else if v, ok := m.Value(); ok {
					cd.Selected = k == dayKey(v)
				}
				cd.Pressed = boolStr(cd.Selected)
				cd.Disabled = disabledAttr(cd.Unavail)
				if cd.Today {
					cd.Current = "date"
				}
				if !cd.Outside && ((rovingOnShow && k == fk) || (!rovingOnShow && i == 0 && day.Equal(ms))) {
					cd.Roving = true
				}
				cd.Tab = "-1"
				if cd.Roving {
					cd.Tab = "0"
				}
				week.Days = append(week.Days, cd)
			}
			// A sixth week is only drawn when the month needs it.
			if w == 5 && week.Days[0].Outside {
				break
			}
			cm.Weeks = append(cm.Weeks, week)
		}
		out[i] = cm
	}
	return out
}

// pick chooses a day.
func (c *Calendar) pick(key int) {
	m := c.model()
	d, ok := dayFromKey(key)
	if !ok {
		return
	}
	m.focus = d
	done := m.pick(d)
	c.Context().AfterCommit(c.focusRoving)
	if done {
		m.dayPicked()
	}
}

func dayFromKey(k int) (time.Time, bool) {
	y, mo, d := k/10000, (k/100)%100, k%100
	if y < 1 || mo < 1 || mo > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	return Date(y, time.Month(mo), d), true
}

// prev and Next page the months.
func (c *Calendar) prev() { c.page(-1) }

// next shows the next month.
func (c *Calendar) next() { c.page(+1) }

func (c *Calendar) page(d int) {
	m := c.model()
	first := m.Month()
	target := first.AddDate(0, -1, 0)
	if d > 0 {
		target = first.AddDate(0, m.monthCount(), 0)
	}
	// A month with no pickable day is not paged to.
	if !m.monthAvailable(target) {
		return
	}
	m.shift(d)
}

// key moves the key position.
func (c *Calendar) key(e *oneui.Event) {
	m := c.model()
	f := m.Focus()
	var to time.Time
	switch e.Key {
	case "ArrowLeft", "Left":
		to = addDays(f, -1)
	case "ArrowRight", "Right":
		to = addDays(f, 1)
	case "ArrowUp", "Up":
		to = addDays(f, -7)
	case "ArrowDown", "Down":
		to = addDays(f, 7)
	case "Home":
		to = addDays(f, -weekColumn(m.Culture, f))
	case "End":
		to = addDays(f, 6-weekColumn(m.Culture, f))
	case "PageUp":
		to = addMonths(f, -monthsStep(e))
	case "PageDown":
		to = addMonths(f, monthsStep(e))
	default:
		return
	}
	e.PreventDefault()
	m.moveFocus(to)
	c.Context().AfterCommit(c.focusRoving)
}

func monthsStep(e *oneui.Event) int {
	if e.Modifiers&changeset.ModShift != 0 {
		return 12
	}
	return 1
}

// focusRoving moves keyboard focus to the day the keys are on, once the grid
// has been rebuilt.
func (c *Calendar) focusRoving() { _ = c.Roving.Focus() }

func (c *Calendar) monthGrid() []calMonth { return c.months }

func (c *Calendar) weekHeads() []calHead { return c.heads }

// weekColumn is the place of a day in its week, 0 for the first.
func weekColumn(c locale.Culture, t time.Time) int {
	return int(t.Weekday()-c.FirstWeekday()+7) % 7
}
