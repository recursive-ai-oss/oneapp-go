package oneapp

import (
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneui/changeset"
)

// A handler gets the touch lists of a finger and may write a cut's data.
func TestHandlersGetTouchesAndClipboardData(t *testing.T) {
	var touches []string
	app, w, step := stepped(t, WithHTML(`<body style="margin:0"><div id=pad style="width:100px;height:100px"></div><input id=f value=abc>`),
		WithSetup(func(p Page) {
			d := p.(*native.Document)
			pad, _ := d.Find("#pad")
			for _, typ := range []string{"touchstart", "touchend"} {
				d.On(pad, typ, func(e *changeset.Event) {
					if l := e.TouchLists; l != nil && len(l.ChangedTouches) == 1 && l.ChangedTouches[0].Target == pad {
						touches = append(touches, e.Type)
					}
				})
			}
			f, _ := d.Find("#f")
			d.On(f, "cut", func(e *changeset.Event) {
				e.DataTransfer.SetData("text/plain", "own")
				e.PreventDefault()
			})
		}))
	j := w.injector()
	j.TouchDown(w.plat, 1, 10, 10)
	j.TouchUp(w.plat, 1, 10, 10)
	step()
	if len(touches) != 2 {
		t.Error("touches:", touches)
	}
	d := w.doc
	f, _ := d.Find("#f")
	d.Focus(f)
	d.Page().Cut()
	if s := (clip{a: app.plat}).ReadText(); s != "own" {
		t.Errorf("clipboard %q", s)
	}
}
