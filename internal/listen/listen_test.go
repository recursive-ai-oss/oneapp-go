package listen

import (
	"slices"
	"testing"
)

func TestRemove(t *testing.T) {
	var l List[func()]
	var got []string
	var removeB func()
	l.Add(func() { got = append(got, "a"); removeB() })
	removeB = l.Add(func() { got = append(got, "b") })
	removeC := l.Add(func() { got = append(got, "c") })
	for f := range l.All() {
		f()
	}
	removeC()
	removeC()
	for f := range l.All() {
		f()
	}
	if want := []string{"a", "c", "a"}; !slices.Equal(got, want) || l.Len() != 1 {
		t.Errorf("calls %v, %d left; want %v, 1 left", got, l.Len(), want)
	}
}
