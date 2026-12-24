package oneapp

import (
	"runtime"
	"testing"
)

func TestDefaultPaperFollowsTheRegion(t *testing.T) {
	for _, c := range []struct {
		all, paper, lang string
		want             Paper
	}{
		{"", "", "en_US.UTF-8", PaperLetter},
		{"", "", "de_DE.UTF-8", PaperA4},
		{"", "de_DE", "en_US", PaperA4},
		{"fr_CA@euro", "de_DE", "", PaperLetter},
		{"", "", "C", PaperA4},
		{"", "", "", PaperA4},
	} {
		// Windows and macOS ask the system when the environment says nothing.
		if runtime.GOOS != "linux" && c.all+c.paper+c.lang == "" {
			continue
		}
		t.Setenv("LC_MEASUREMENT", "") // the system settings on Linux
		t.Setenv("LC_ALL", c.all)
		t.Setenv("LC_PAPER", c.paper)
		t.Setenv("LANG", c.lang)
		if got := DefaultPaper(); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
