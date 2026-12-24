package native

import (
	"testing"

	"recursiveai.org/go/onerender"
)

// A blink of a text control's caret redraws the caret and nothing else.
func TestCaretBlinkDamage(t *testing.T) {
	d, err := New(Options{HTML: `<body style="margin:0"><input id=i value=hello><p>text</p>`, Page: onerender.Options{Width: 300, Height: 200, DevicePixelRatio: 1}})
	if err != nil {
		t.Fatal(err)
	}
	el, err := d.Ref().Query("#i")
	if err != nil {
		t.Fatal(err)
	}
	d.Page().Focus(d.PageID(el.ID()), onerender.FocusOptions{})
	if _, err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	now := 0.0
	for range 2 {
		now = d.NextWake(now)
		d.SetTime(now)
		f, err := d.Paint()
		if err != nil {
			t.Fatal(err)
		}
		if f.Empty || f.Full || f.Damage.Dx() > 4 || f.Damage.Dy() > 24 {
			t.Fatalf("blink at %v ms damaged %v (empty %v, full %v)", now, f.Damage, f.Empty, f.Full)
		}
	}
}
