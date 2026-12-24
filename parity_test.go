package oneapp

import (
	"image/color"
	"testing"

	"recursiveai.org/go/onerender"
)

func TestHistoryKey(t *testing.T) {
	for _, c := range []struct {
		key  string
		mods onerender.Modifiers
		mac  bool
		want int
	}{
		{"[", onerender.ModMeta, true, -1}, {"]", onerender.ModMeta, true, 1},
		{"ArrowLeft", onerender.ModAlt, false, -1}, {"ArrowRight", onerender.ModAlt, false, 1},
		{"ArrowLeft", onerender.ModAlt, true, 0}, {"[", onerender.ModMeta, false, 0}, {"[", 0, true, 0},
	} {
		if got := historyKey(c.key, c.mods, c.mac); got != c.want {
			t.Errorf("historyKey(%q, %v, %v) = %d, want %d", c.key, c.mods, c.mac, got, c.want)
		}
	}
}

// Windows hands a packaged program a notification click as an argument.
func TestDeliverToast(t *testing.T) {
	a := &App{}
	var got []string
	a.OnNotificationActivated(func(id, action string) { got = append(got, id+" "+action) })
	a.deliverToast([]string{"--flag", "notification-activation:action=button0&id=build"})
	a.deliverToast([]string{"--flag"})
	if len(got) != 1 || got[0] != "build button0" {
		t.Fatalf("activations %q", got)
	}
}

func TestHexColor(t *testing.T) {
	if got := hexColor("#12abEF"); got != (color.NRGBA{R: 0x12, G: 0xab, B: 0xef, A: 0xff}) {
		t.Errorf("%v", got)
	}
	if got := hexColor("red"); got != (color.NRGBA{A: 0xff}) {
		t.Errorf("%v", got)
	}
}
