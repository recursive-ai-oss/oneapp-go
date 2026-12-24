package oneapp

import (
	"testing"

	"recursiveai.org/go/oneui"
)

// However an element is activated, it hears one click and does its own thing at
// most once: a mouse click, Enter, Space and a click on a label (HTML Standard
// sections 4.6, 4.10 and 4.11.2; DOM Standard section 2.9).
func TestEveryActivationClicksOnce(t *testing.T) {
	const url = "https://example.com/"
	// What the element does when the click goes through: submits its form,
	// opens its link, changes its checkedness or opens its details.
	type effects struct{ submit, link, input, open int }
	elements := []struct {
		name  string
		build func(s *scripted)
		// enter and space say which keys activate it.
		enter, space bool
		want         effects
	}{
		{"link", func(s *scripted) {
			s.el("form", "a", "x", "href", url)
			s.text("x", "Read")
		}, true, false, effects{link: 1}},
		{"button", func(s *scripted) {
			s.el("form", "button", "x")
			s.text("x", "Go")
		}, true, true, effects{submit: 1}},
		{"submit input", func(s *scripted) {
			s.el("form", "input", "x", "type", "submit")
		}, true, true, effects{submit: 1}},
		{"image button", func(s *scripted) {
			s.el("form", "input", "x", "type", "image", "alt", "Go", "width", "40", "height", "20")
		}, true, true, effects{submit: 1}},
		{"checkbox", func(s *scripted) {
			s.el("form", "input", "x", "type", "checkbox")
		}, false, true, effects{input: 1}},
		{"radio", func(s *scripted) {
			s.el("form", "input", "x", "type", "radio", "name", "r")
		}, false, true, effects{input: 1}},
		{"summary", func(s *scripted) {
			s.el("form", "details", "d")
			s.el("d", "summary", "x")
			s.text("x", "More")
			s.count("d", "toggle")
		}, true, true, effects{open: 1}},
	}
	listeners := []struct {
		name string
		what change
		// goes says which elements still do their own thing.
		goes func(element string) effects
	}{
		{"nothing", keep, nil},
		{"preventDefault", prevent, func(string) effects { return effects{} }},
		{"disables", set("disabled", ""), func(element string) effects {
			switch element {
			case "link":
				return effects{link: 1}
			case "summary":
				return effects{open: 1}
			case "checkbox", "radio":
				// Disabling does not undo the change already made, nor stop
				// its events (HTML Standard section 4.10.5).
				return effects{input: 1}
			}
			return effects{}
		}},
		{"removes", drop, func(element string) effects {
			// A removed link is still followed; a removed button, box or
			// summary has nothing left to do.
			if element == "link" {
				return effects{link: 1}
			}
			return effects{}
		}},
	}
	for _, el := range elements {
		ways := []string{"mouse"}
		if el.enter {
			ways = append(ways, "Enter")
		}
		if el.space {
			ways = append(ways, "Space")
		}
		if el.name == "checkbox" || el.name == "radio" || el.name == "button" {
			ways = append(ways, "label")
		}
		for _, way := range ways {
			for _, l := range listeners {
				t.Run(el.name+"/"+way+"/"+l.name, func(t *testing.T) {
					submits := 0
					s := &scripted{build: func(s *scripted) {
						s.el("", "form", "form")
						el.build(s)
						if way == "label" {
							s.el("form", "label", "l", "for", "x")
							s.text("l", "Name")
						}
						s.count("x", "click")
						s.count("x", "input")
						s.count("form", "submit")
						s.when("x", "click", "x", l.what)
					}}
					app, step := headless(t, WithRoot(func() oneui.Component { return s }),
						WithFormSubmit(func(*Window, FormSubmission) { submits++ }))
					step()
					w := app.Main()
					switch way {
					case "mouse":
						click(t, w, "#x")
					case "label":
						click(t, w, "#l")
					default:
						focus(t, w, s, "x")
						press(t, w, way)
					}
					want := el.want
					if l.goes != nil {
						want = l.goes(el.name)
					}
					got := effects{submit: s.seen["form submit"], link: len(app.openedURLs()),
						input: s.seen["x input"], open: s.seen["d toggle"]}
					if got != want {
						t.Errorf("did %+v, want %+v", got, want)
					}
					if n := s.seen["x click"]; n != 1 {
						t.Errorf("%d clicks, want 1", n)
					}
					if submits != want.submit {
						t.Errorf("%d submissions reached the program, want %d", submits, want.submit)
					}
				})
			}
		}
	}
}
