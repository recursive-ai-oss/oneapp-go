package oneapp

import (
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
)

// The keys that open a closed drop-down, and those that step through it, each
// act once in a window: one change for one step, no submission of the form
// around the drop-down, and no keyup for the key that opened it.
func TestDropDownKeys(t *testing.T) {
	build := func(s *scripted) {
		s.el("", "form", "form")
		s.el("form", "select", "x")
		for _, o := range []struct{ id, text string }{{"a", "one"}, {"b", "two"}, {"c", "three"}} {
			s.el("x", "option", o.id, "value", o.text)
			s.text(o.id, o.text)
		}
		s.el("form", "button", "send")
		s.text("send", "Go")
		s.count("x", "change")
		s.count("x", "input")
		s.on("x", "keyup", func(e *oneui.Event) { s.seen["keyup "+e.Key]++ })
		s.count("form", "submit")
	}
	open := func(t *testing.T) (*Window, *scripted, func() string) {
		_, w, s := show(t, build)
		focus(t, w, s, "x")
		return w, s, func() string {
			st, _ := w.doc.Page().State(w.doc.PageID(s.ids["x"]))
			return st.Value
		}
	}
	for _, key := range []string{"Enter", "Space", "F4", "Alt+ArrowDown", "Alt+ArrowUp"} {
		t.Run(key, func(t *testing.T) {
			w, s, value := open(t)
			press(t, w, key)
			opener := key[strings.LastIndexByte(key, '+')+1:]
			if opener == "Space" {
				opener = " "
			}
			if n := s.seen["keyup "+opener]; n != 0 {
				t.Errorf("%d keyups for the key that opened the list", n)
			}
			// Right steps a closed drop-down and leaves an open list alone.
			press(t, w, "ArrowRight")
			if v, n := value(), s.seen["x change"]; v != "one" || n != 0 {
				t.Fatalf("the list did not open: value %q, %d changes", v, n)
			}
			for _, k := range []string{"ArrowDown", "Enter"} {
				press(t, w, k)
				if v := value(); v != "two" || s.seen["x change"] != 1 || s.seen["x input"] != 1 {
					t.Errorf("after %s: value %q with %v", k, v, s.seen)
				}
			}
			// The list is closed again.
			press(t, w, "ArrowRight")
			if v := value(); v != "three" || s.seen["x change"] != 2 {
				t.Errorf("after closing: value %q with %v", v, s.seen)
			}
			if n := s.seen["form submit"]; n != 0 {
				t.Errorf("%d submits", n)
			}
		})
	}
	t.Run("Left and Right", func(t *testing.T) {
		w, s, value := open(t)
		for i, step := range []struct{ key, want string }{{"ArrowRight", "two"}, {"ArrowRight", "three"}, {"ArrowLeft", "two"}} {
			press(t, w, step.key)
			if v := value(); v != step.want || s.seen["x change"] != i+1 || s.seen["x input"] != i+1 {
				t.Fatalf("after %s: value %q with %v", step.key, v, s.seen)
			}
		}
		if n := s.seen["form submit"]; n != 0 {
			t.Errorf("%d submits", n)
		}
	})
}
