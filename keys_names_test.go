package oneapp

import "testing"

// A side-specific modifier is named as the platform names it.
func TestSideModifierNames(t *testing.T) {
	for _, name := range []string{"LeftShift", "RightControl", "leftalt"} {
		if _, _, err := parseKeys(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
