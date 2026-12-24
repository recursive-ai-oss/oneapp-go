package mobilebuild

import (
	"strings"
	"testing"
)

func TestGoVersionCheck(t *testing.T) {
	for _, v := range []string{"go1.24", "go1.24.13", "go1.25.14", "go1.26.8 X:someexperiment"} {
		if err := checkGoVersion(v); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	for _, v := range []string{"go1.23.12", "go1.27", "go1.27.0", "go1.26rc1", "go1.26.x", "devel go1.27-abcdef", ""} {
		err := checkGoVersion(v)
		if err == nil || !strings.Contains(err.Error(), "1.24.x, 1.25.x, 1.26.x") {
			t.Errorf("%q: %v", v, err)
		}
	}
}
