package manifest

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Version is up to four numbers and an optional pre-release label.
type Version struct {
	n   [4]uint64
	pre []string
}

// Parse reads a version.
func Parse(s string) (Version, error) {
	var v Version
	if s == "" || len(s) > 128 {
		return v, fmt.Errorf("version %q is empty or too long", Clip(s))
	}
	core, _, _ := strings.Cut(s, "+") // build metadata does not order versions
	core, pre, hasPre := strings.Cut(core, "-")
	parts := strings.Split(core, ".")
	if len(parts) > len(v.n) {
		return v, fmt.Errorf("version %q has more than four numbers", Clip(s))
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 63)
		if err != nil {
			return v, fmt.Errorf("version %q is not numbers separated by dots", Clip(s))
		}
		v.n[i] = n
	}
	if hasPre {
		v.pre = strings.Split(pre, ".")
	}
	return v, nil
}

// ParseVersion returns the numbers of a version as an updater reads it: one to
// four numbers separated by dots, an optional pre-release after "-" and build
// metadata after "+".
func ParseVersion(s string) ([]uint64, error) {
	v, err := Parse(s)
	if err != nil {
		return nil, fmt.Errorf("update: %w", err)
	}
	core, _, _ := strings.Cut(s, "+")
	core, _, _ = strings.Cut(core, "-")
	return v.n[:strings.Count(core, ".")+1], nil
}

// CompareVersions orders two versions as an updater does (Semantic Versioning
// 2.0.0, clause 11): -1 when a is older than b, 0 when they are equal and 1 when
// it is newer. 1.0 equals 1.0.0.0.
func CompareVersions(a, b string) (int, error) {
	x, err := Parse(a)
	if err != nil {
		return 0, fmt.Errorf("update: %w", err)
	}
	y, err := Parse(b)
	if err != nil {
		return 0, fmt.Errorf("update: %w", err)
	}
	return x.Compare(y), nil
}

// compare orders versions as Semantic Versioning 2.0.0 section 11 does, with a
// fourth number as Windows packages have; 1.0 equals 1.0.0.0.
// Compare returns -1, 0 or 1 as a is older than, equal to or newer than b.
func (a Version) Compare(b Version) int {
	for i := range a.n {
		if c := cmp.Compare(a.n[i], b.n[i]); c != 0 {
			return c
		}
	}
	if len(a.pre) == 0 || len(b.pre) == 0 {
		return cmp.Compare(len(b.pre), len(a.pre)) // a pre-release comes first
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, ex := strconv.ParseUint(a.pre[i], 10, 63)
		y, ey := strconv.ParseUint(b.pre[i], 10, 63)
		var c int
		switch {
		case ex == nil && ey == nil:
			c = cmp.Compare(x, y)
		case ex == nil:
			c = -1
		case ey == nil:
			c = 1
		default:
			c = strings.Compare(a.pre[i], b.pre[i])
		}
		if c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a.pre), len(b.pre))
}

// Clip shortens untrusted text for an error message.
func Clip(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}
