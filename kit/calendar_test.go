package kit

import (
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/locale"
	"recursiveai.org/go/oneui/oneuitest"
)

func TestCalendarRenders(t *testing.T) {
	m := NewCalendarModel()
	m.Today = Date(2026, 3, 15)
	page := oneuitest.Mount(t, &Calendar{Model: m})
	if n := strings.Count(page.HTML(), `role="gridcell"`); n != 35 {
		t.Fatalf("gridcells = %d, want 35\n%s", n, page.HTML())
	}
}

func TestCalendarCulture(t *testing.T) {
	m := NewCalendarModel()
	m.Culture = locale.CultureFor("de")
	m.SetValue(Date(2026, time.December, 11))
	months := buildMonths(m)
	if got := months[0].Title; got != "Dezember 2026" {
		t.Errorf("title %q", got)
	}
	// Weeks start on Monday: the first cell of December 2026 is 30 November.
	if got := months[0].Weeks[0].Days[0].Label; got != "Montag, 30. November 2026" {
		t.Errorf("first day %q", got)
	}
}
