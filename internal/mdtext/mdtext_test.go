package mdtext

import "testing"

func TestRowStarts(t *testing.T) {
	if got := RowStarts("abcdefg", 3); len(got) != 3 || got[1] != 3 || got[2] != 6 {
		t.Errorf("%v", got)
	}
	// A wide character that does not fit moves to the next row.
	if got := RowStarts("ab\u4e16", 3); len(got) != 2 || got[1] != 2 {
		t.Errorf("wide: %v", got)
	}
	if got := RowStarts("anything", 0); len(got) != 1 {
		t.Errorf("no wrap: %v", got)
	}
}
