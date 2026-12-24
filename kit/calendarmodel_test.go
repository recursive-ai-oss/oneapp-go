package kit

import (
	"testing"
	"time"
)

func TestCalendarRange(t *testing.T) {
	m := NewRangeModel()
	changes := 0
	m.OnChange(func() { changes++ })
	d := func(day int) time.Time { return Date(2026, time.March, day) }
	if m.pick(d(10)) {
		t.Fatal("the first click does not complete a range")
	}
	if a, b := m.Range(); !a.Equal(d(10)) || !b.IsZero() {
		t.Fatalf("after one click: %v %v", a, b)
	}
	if !m.pick(d(20)) {
		t.Fatal("the second click completes it")
	}
	if a, b := m.Range(); !a.Equal(d(10)) || !b.Equal(d(20)) {
		t.Fatalf("range %v..%v", a, b)
	}
	m.pick(d(5)) // a third click starts over
	if a, b := m.Range(); !a.Equal(d(5)) || !b.IsZero() {
		t.Fatalf("after the third click: %v %v", a, b)
	}
	m.pick(d(2)) // before the start: swapped
	if a, b := m.Range(); !a.Equal(d(2)) || !b.Equal(d(5)) {
		t.Fatalf("a click before the start swaps: %v %v", a, b)
	}
	if changes != 4 {
		t.Fatalf("OnChange ran %d times, want 4", changes)
	}
}

func TestCalendarLimits(t *testing.T) {
	m := NewCalendarModel()
	m.Min, m.Max = Date(2026, time.March, 2), Date(2026, time.April, 20)
	if !m.IsUnavailable(Date(2026, time.March, 1)) || m.IsUnavailable(Date(2026, time.March, 2)) || m.IsUnavailable(Date(2026, time.April, 20)) || !m.IsUnavailable(Date(2026, time.April, 21)) {
		t.Fatal("Min and Max are inclusive")
	}
	if m.pick(Date(2026, time.March, 1)) {
		t.Fatal("an unavailable day cannot be picked")
	}
	if _, ok := m.Value(); ok {
		t.Fatal("nothing should be selected")
	}
	if !m.monthAvailable(Date(2026, time.April, 1)) || m.monthAvailable(Date(2026, time.May, 1)) || m.monthAvailable(Date(2026, time.February, 1)) {
		t.Fatal("month availability follows the limits")
	}
}

func TestAddMonthsClampsTheDay(t *testing.T) {
	if got := addMonths(Date(2026, time.January, 31), 1); !got.Equal(Date(2026, time.February, 28)) {
		t.Fatalf("31 January + 1 month = %v", got)
	}
}

func TestBuildMonths(t *testing.T) {
	m := NewCalendarModel()
	m.Today = Date(2026, time.March, 15)
	months := buildMonths(m)
	if len(months) != 1 || months[0].Title != "March 2026" {
		t.Fatalf("months = %+v", months[0].Title)
	}
	cells, roving, today := 0, 0, 0
	for _, w := range months[0].Weeks {
		for _, d := range w.Days {
			cells++
			if d.Roving {
				roving++
			}
			if d.Today {
				today++
			}
		}
	}
	if cells != 35 || roving != 1 || today != 1 {
		t.Fatalf("cells %d roving %d today %d", cells, roving, today)
	}
}
