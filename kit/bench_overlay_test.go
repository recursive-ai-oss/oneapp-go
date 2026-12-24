package kit

import (
	"testing"
	"time"

	"recursiveai.org/go/oneui/oneuitest"
)

// BenchmarkCalendarMount builds a month grid in the reference document.
func BenchmarkCalendarMount(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		m := NewCalendarModel()
		m.Today = Date(2026, time.March, 15)
		oneuitest.Mount(b, &Calendar{Model: m})
	}
}

// BenchmarkCalendarPick changes the selection of a mounted calendar: only the
// cells whose state changed are rewritten.
func BenchmarkCalendarPick(b *testing.B) {
	m := NewCalendarModel()
	m.Today = Date(2026, time.March, 15)
	oneuitest.Mount(b, &Calendar{Model: m})
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		m.pick(Date(2026, time.March, 1+i%28))
		i++
	}
}

// BenchmarkToasterShow adds a toast to a mounted toaster.
func BenchmarkToasterShow(b *testing.B) {
	m := &ToastModel{}
	oneuitest.Mount(b, &Toaster{Model: m})
	b.ReportAllocs()
	for b.Loop() {
		id := m.Show(Toast{Title: "Saved", Duration: -1})
		m.Dismiss(id)
	}
}
