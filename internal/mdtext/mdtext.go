// Package mdtext measures text the way the Markdown editor lays it out: in the
// cells of a fixed-width font.
package mdtext

import "unicode"

// Cells returns how many columns of a fixed-width grid r takes: 0 for a
// combining or zero-width character, 2 for a wide East Asian one, else 1.
func Cells(r rune) int {
	switch {
	case r == 0x200B || r == 0x200D || r == 0xFE0F || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
		return 0
	case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE6F, r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1F64F, r >= 0x1F900 && r <= 0x1F9FF,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

// RowStarts returns the offsets within line where each visual row begins when
// the line wraps at cols cells (break anywhere, as a fixed-width editor
// shows it). It always starts with 0.
func RowStarts(line string, cols int) []int {
	starts := []int{0}
	if cols <= 0 {
		return starts
	}
	used := 0
	for i, r := range line {
		w := Cells(r)
		if used+w > cols && used > 0 {
			starts = append(starts, i)
			used = 0
		}
		used += w
	}
	return starts
}

// CellsIn returns the cells text takes.
func CellsIn(text string) int {
	n := 0
	for _, r := range text {
		n += Cells(r)
	}
	return n
}
