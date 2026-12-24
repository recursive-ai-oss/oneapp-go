package oneapp

import (
	"fmt"
	"strings"
	"testing"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"

	"recursiveai.org/go/oneapp/internal/inspect"
)

// scripted is a component whose tree and listeners a test builds by hand.
type scripted struct {
	oneui.Base
	build func(s *scripted)
	root  changeset.NodeID
	ids   map[string]changeset.NodeID
	seen  map[string]int
}

func (s *scripted) Build(parent, before changeset.NodeID) {
	s.ids, s.seen = map[string]changeset.NodeID{}, map[string]int{}
	ctx := s.Context()
	s.root = ctx.CreateElement("div")
	s.build(s)
	ctx.Insert(parent, s.root, before)
	s.Adopt(s.root)
}

func (s *scripted) Update(uint64) {}

// el appends an element to the node with id parent, or to the root for "".
// attrs are names and values in turn.
func (s *scripted) el(parent, tag, id string, attrs ...string) changeset.NodeID {
	ctx := s.Context()
	n := ctx.CreateElement(tag)
	if id != "" {
		ctx.SetAttribute(n, "id", id)
		s.ids[id] = n
	}
	for i := 0; i+1 < len(attrs); i += 2 {
		ctx.SetAttribute(n, attrs[i], attrs[i+1])
	}
	p := s.root
	if parent != "" {
		p = s.ids[parent]
	}
	ctx.Insert(p, n, 0)
	return n
}

func (s *scripted) text(parent, t string) {
	ctx := s.Context()
	ctx.Insert(s.ids[parent], ctx.CreateText(t), 0)
}

func (s *scripted) on(id, typ string, fn func(*oneui.Event)) {
	s.Context().AddListener(s.ids[id], typ, fn)
}

// count counts the events of a type that reach the node, as s.seen[id+" "+typ].
func (s *scripted) count(id, typ string) {
	s.on(id, typ, func(*oneui.Event) { s.seen[id+" "+typ]++ })
}

// change is something a listener does to the element with id.
type change func(s *scripted, id string, e *oneui.Event)

func keep(*scripted, string, *oneui.Event)          {}
func prevent(_ *scripted, _ string, e *oneui.Event) { e.PreventDefault() }
func drop(s *scripted, id string, _ *oneui.Event)   { s.Context().Remove(s.ids[id]) }

func set(name, value string) change {
	return func(s *scripted, id string, _ *oneui.Event) { s.Context().SetAttribute(s.ids[id], name, value) }
}

func unset(name string) change {
	return func(s *scripted, id string, _ *oneui.Event) { s.Context().RemoveAttribute(s.ids[id], name) }
}

// when makes a listener of type typ on the node at apply what to target.
func (s *scripted) when(at, typ, target string, what change) {
	s.on(at, typ, func(e *oneui.Event) { what(s, target, e) })
}

func show(t *testing.T, build func(s *scripted)) (*App, *Window, *scripted) {
	t.Helper()
	s := &scripted{build: build}
	app, step := headless(t, WithRoot(func() oneui.Component { return s }))
	step()
	return app, app.Main(), s
}

func click(t *testing.T, w *Window, selector string) {
	t.Helper()
	if err := inspect.Click(w, selector); err != nil {
		t.Fatal(err)
	}
}

func press(t *testing.T, w *Window, keys string) {
	t.Helper()
	if err := inspect.Press(w, keys); err != nil {
		t.Fatal(err)
	}
}

func focus(t *testing.T, w *Window, s *scripted, id string) {
	t.Helper()
	if err := w.doc.Focus(s.ids[id]); err != nil {
		t.Fatal(err)
	}
	inspect.Settle(w.app)
}

func checked(w *Window, s *scripted, id string) bool {
	st, _ := w.doc.Page().State(w.doc.PageID(s.ids[id]))
	return st.Checked
}

// What a click listener does to a submit button counts for the click's own
// default action (HTML Standard 4.10.6 and 4.10.21.3).
func TestClickListenerAndSubmit(t *testing.T) {
	changes := []struct {
		name, on string
		what     change
		want     int
	}{
		{"nothing", "send", keep, 1},
		{"preventDefault", "send", prevent, 0},
		{"disables", "send", set("disabled", ""), 0},
		{"disables fieldset", "set", set("disabled", ""), 0},
		{"changes type", "send", set("type", "button"), 0},
		{"removes button", "send", drop, 0},
		{"removes form", "form", drop, 0},
	}
	buttons := []struct{ name, tag, typ string }{
		{"button", "button", "submit"}, {"input", "input", "submit"},
	}
	for _, b := range buttons {
		for _, c := range changes {
			t.Run(b.name+"/"+c.name, func(t *testing.T) {
				_, w, s := show(t, func(s *scripted) {
					s.el("", "form", "form")
					s.el("form", "fieldset", "set")
					s.el("set", b.tag, "send", "type", b.typ, "value", "Go", "style", "width:60px;height:20px")
					if b.tag == "button" {
						s.text("send", "Go")
					}
					s.when("send", "click", c.on, c.what)
					s.count("form", "submit")
				})
				click(t, w, "#send")
				if got := s.seen["form submit"]; got != c.want {
					t.Errorf("%d submits, want %d", got, c.want)
				}
			})
		}
	}
}

// The same holds for a listener further up, and for one the program added.
func TestOtherListenersAndSubmit(t *testing.T) {
	for _, at := range []string{"form", "outer", "host"} {
		t.Run(at, func(t *testing.T) {
			_, w, s := show(t, func(s *scripted) {
				s.el("", "div", "outer")
				s.el("outer", "form", "form")
				s.el("form", "button", "send")
				s.text("send", "Go")
				s.count("send", "click")
				if at != "host" {
					s.when(at, "click", "send", set("disabled", ""))
				}
				s.count("form", "submit")
			})
			if at == "host" {
				w.doc.On(s.ids["send"], "click", func(*changeset.Event) {
					_ = w.doc.SetAttribute(s.ids["send"], "disabled", "")
				})
			}
			click(t, w, "#send")
			if s.seen["send click"] != 1 || s.seen["form submit"] != 0 {
				t.Errorf("%v", s.seen)
			}
		})
	}
}

// A submit listener's changes are in the submitted entries (HTML Standard
// 4.10.21.3: the entry list is made after the submit event).
func TestSubmitListenerChangesEntries(t *testing.T) {
	var got []FormEntry
	s := &scripted{build: func(s *scripted) {
		s.el("", "form", "form")
		s.el("form", "input", "h", "type", "hidden", "name", "h", "value", "old")
		s.el("form", "button", "send")
		s.text("send", "Go")
		s.when("form", "submit", "h", set("value", "new"))
	}}
	app, step := headless(t, WithRoot(func() oneui.Component { return s }),
		WithFormSubmit(func(_ *Window, f FormSubmission) { got = f.Entries }))
	step()
	click(t, app.Main(), "#send")
	if len(got) != 1 || got[0].Value != "new" {
		t.Fatalf("entries %+v", got)
	}
}

// Implicit submission clicks the form's default button (HTML Standard
// 4.10.21.2), so what the listeners before it do counts.
func TestEnterSubmit(t *testing.T) {
	for _, c := range []struct {
		name, focus, at, typ string
		what                 change
		want                 int
	}{
		{"nothing", "field", "send", "click", keep, 1},
		{"click disables", "field", "send", "click", set("disabled", ""), 0},
		{"keydown disables", "field", "field", "keydown", set("disabled", ""), 0},
		// Without its button the form has one field left, and Enter in it
		// submits the form (HTML Standard section 4.10.21.2).
		{"keydown removes", "field", "field", "keydown", drop, 1},
		{"beforeinput disables", "field", "field", "beforeinput", set("disabled", ""), 0},
		{"change disables", "field", "field", "change", set("disabled", ""), 0},
		{"keydown on button disables", "send", "send", "keydown", set("disabled", ""), 0},
		{"click on button disables", "send", "send", "click", set("disabled", ""), 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, w, s := show(t, func(s *scripted) {
				s.el("", "form", "form")
				s.el("form", "input", "field")
				s.el("form", "button", "send")
				s.text("send", "Go")
				s.when(c.at, c.typ, "send", c.what)
				s.count("form", "submit")
			})
			focus(t, w, s, c.focus)
			if c.typ == "change" {
				press(t, w, "A")
			}
			press(t, w, "Enter")
			if got := s.seen["form submit"]; got != c.want {
				t.Errorf("%d submits, want %d", got, c.want)
			}
		})
	}
	// Space clicks a button when the key comes up.
	t.Run("keyup disables", func(t *testing.T) {
		_, w, s := show(t, func(s *scripted) {
			s.el("", "form", "form")
			s.el("form", "button", "send")
			s.text("send", "Go")
			s.when("send", "keyup", "send", set("disabled", ""))
			s.count("form", "submit")
		})
		focus(t, w, s, "send")
		press(t, w, "Space")
		if got := s.seen["form submit"]; got != 0 {
			t.Errorf("%d submits, want 0", got)
		}
	})
}

// HTML Standard 4.10.6 and 4.10.21.4, resetting a form.
func TestClickListenerAndReset(t *testing.T) {
	for _, tag := range []string{"button", "input"} {
		for _, c := range []struct {
			name, on string
			what     change
			reset    bool
		}{
			{"nothing", "r", keep, true},
			{"preventDefault", "r", prevent, false},
			{"disables", "r", set("disabled", ""), false},
			{"changes type", "r", set("type", "button"), false},
			{"removes button", "r", drop, false},
		} {
			t.Run(tag+"/"+c.name, func(t *testing.T) {
				_, w, s := show(t, func(s *scripted) {
					s.el("", "form", "form")
					s.el("form", "input", "field")
					s.el("form", tag, "r", "type", "reset", "value", "Reset", "style", "width:60px;height:20px")
					s.when("r", "click", c.on, c.what)
				})
				focus(t, w, s, "field")
				press(t, w, "A")
				click(t, w, "#r")
				st, _ := w.doc.Page().State(w.doc.PageID(s.ids["field"]))
				if (st.Value == "") != c.reset {
					t.Errorf("value %q, reset wanted %v", st.Value, c.reset)
				}
			})
		}
	}
}

// Checkboxes and radio buttons change before the click listeners run; input
// and change follow unless the click is cancelled or the control has left the
// document. Disabling it does not stop them (HTML Standard 4.10.5).
func TestClickListenerAndCheckable(t *testing.T) {
	for _, typ := range []string{"checkbox", "radio"} {
		for _, c := range []struct {
			name    string
			what    change
			changes int
			checked bool
		}{
			{"nothing", keep, 1, true},
			{"preventDefault", prevent, 0, false},
			{"disables", set("disabled", ""), 1, true},
			{"removes", drop, 0, false},
			{"changes type", set("type", "text"), 0, false},
			{"removes and cancels", func(s *scripted, id string, e *oneui.Event) { drop(s, id, e); e.PreventDefault() }, 0, false},
		} {
			for _, by := range []string{"mouse", "Space"} {
				t.Run(typ+"/"+c.name+"/"+by, func(t *testing.T) {
					_, w, s := show(t, func(s *scripted) {
						s.el("", "div", "box")
						s.el("box", "input", "c", "type", typ)
						s.when("c", "click", "c", c.what)
						s.count("box", "change")
					})
					if by == "mouse" {
						click(t, w, "#c")
					} else {
						focus(t, w, s, "c")
						press(t, w, "Space")
					}
					if got := s.seen["box change"]; got != c.changes {
						t.Errorf("%d changes, want %d", got, c.changes)
					}
					if !strings.HasPrefix(c.name, "removes") && c.name != "changes type" && checked(w, s, "c") != c.checked {
						t.Errorf("checked %v, want %v", !c.checked, c.checked)
					}
				})
			}
		}
	}
}

// A box whose state the component holds ends up as the component says.
func TestControlledCheckbox(t *testing.T) {
	for _, by := range []string{"mouse", "Space", "label"} {
		t.Run(by, func(t *testing.T) {
			_, w, s := show(t, func(s *scripted) {
				s.el("", "input", "c", "type", "checkbox")
				s.el("", "label", "l", "for", "c")
				s.text("l", "Done")
				on := false
				s.on("c", "click", func(*oneui.Event) {
					on = !on
					s.Context().SetPropertyBool(s.ids["c"], "checked", on)
				})
			})
			for _, want := range []bool{true, false} {
				switch by {
				case "mouse":
					click(t, w, "#c")
				case "label":
					click(t, w, "#l")
				default:
					focus(t, w, s, "c")
					press(t, w, "Space")
				}
				if checked(w, s, "c") != want {
					t.Fatalf("checked %v, want %v", !want, want)
				}
			}
		})
	}
}

// A label passes its click on to the control it labels then (HTML Standard
// 4.10.4).
func TestClickListenerAndLabel(t *testing.T) {
	for _, c := range []struct {
		name, on string
		what     change
		a, b     bool
	}{
		{"nothing", "l", keep, true, false},
		{"preventDefault", "l", prevent, false, false},
		{"disables the control", "a", set("disabled", ""), false, false},
		{"labels another", "l", set("for", "b"), false, true},
		{"removes the control", "a", drop, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, w, s := show(t, func(s *scripted) {
				s.el("", "label", "l", "for", "a")
				s.text("l", "Choose")
				s.el("", "input", "a", "type", "checkbox")
				s.el("", "input", "b", "type", "checkbox")
				s.when("l", "click", c.on, c.what)
				s.count("a", "click")
			})
			click(t, w, "#l")
			if c.name == "removes the control" {
				if s.seen["a click"] != 0 {
					t.Error("the removed control was clicked")
				}
				return
			}
			if checked(w, s, "a") != c.a || checked(w, s, "b") != c.b {
				t.Errorf("checked %v %v, want %v %v", checked(w, s, "a"), checked(w, s, "b"), c.a, c.b)
			}
		})
	}
}

// An a element's href is read after the listeners, and the element is followed
// even when they removed it (HTML Standard 4.6, following hyperlinks).
func TestClickListenerAndLink(t *testing.T) {
	const old, other = "https://example.com/old", "https://example.com/new"
	for _, c := range []struct {
		name string
		what change
		want string
	}{
		{"nothing", keep, old},
		{"preventDefault", prevent, ""},
		{"removes href", unset("href"), ""},
		{"changes href", set("href", other), other},
		{"removes the link", drop, old},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, w, _ := show(t, func(s *scripted) {
				s.el("", "a", "a", "href", old)
				s.el("a", "span", "in")
				s.text("in", "Read")
				s.when("in", "click", "a", c.what)
			})
			click(t, w, "#in")
			got := app.openedURLs()
			if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || got[0] != c.want) {
				t.Errorf("opened %q, want %q", got, c.want)
			}
		})
	}
}

// Only the summary of a details element toggles it (HTML Standard 4.11.2).
func TestClickListenerAndSummary(t *testing.T) {
	for _, c := range []struct {
		name string
		what change
		open bool
	}{
		{"nothing", keep, true},
		{"preventDefault", prevent, false},
		{"removes summary", drop, false},
		{"moves summary", func(s *scripted, id string, _ *oneui.Event) {
			s.Context().Move(s.root, s.ids[id], 0)
		}, false},
	} {
		for _, by := range []string{"mouse", "Enter"} {
			t.Run(c.name+"/"+by, func(t *testing.T) {
				_, w, s := show(t, func(s *scripted) {
					s.el("", "details", "d")
					s.el("d", "summary", "sum")
					s.text("sum", "More")
					s.when("sum", "click", "sum", c.what)
				})
				if by == "mouse" {
					click(t, w, "#sum")
				} else {
					focus(t, w, s, "sum")
					press(t, w, "Enter")
				}
				_, open := w.doc.Ref().Node(s.ids["d"]).Attributes()["open"]
				if open != c.open {
					t.Errorf("open %v, want %v", open, c.open)
				}
			})
		}
	}
}

// popovertarget and commandfor buttons (HTML Standard 4.10.6 and 6.12).
func TestClickListenerAndInvokers(t *testing.T) {
	for _, kind := range []string{"popover", "dialog"} {
		changes := []struct {
			name string
			what change
			want string
		}{
			{"nothing", keep, "p"},
			{"preventDefault", prevent, ""},
			{"disables", set("disabled", ""), ""},
			{"removes button", drop, ""},
		}
		if kind == "popover" {
			changes = append(changes, []struct {
				name string
				what change
				want string
			}{
				{"retargets", set("popovertarget", "q"), "q"},
				{"drops target", unset("popovertarget"), ""},
			}...)
		} else {
			changes = append(changes, []struct {
				name string
				what change
				want string
			}{
				{"retargets", set("commandfor", "q"), "q"},
				{"drops command", unset("command"), ""},
			}...)
		}
		for _, c := range changes {
			t.Run(kind+"/"+c.name, func(t *testing.T) {
				_, w, s := show(t, func(s *scripted) {
					if kind == "popover" {
						s.el("", "button", "b", "popovertarget", "p")
					} else {
						s.el("", "button", "b", "command", "show-modal", "commandfor", "p")
					}
					s.text("b", "Open")
					for _, id := range []string{"p", "q"} {
						if kind == "popover" {
							s.el("", "div", id, "popover", "auto")
						} else {
							s.el("", "dialog", id)
						}
						s.text(id, id)
					}
					s.when("b", "click", "b", c.what)
				})
				click(t, w, "#b")
				got := ""
				for _, id := range []string{"p", "q"} {
					if w.doc.Page().InTopLayer(w.doc.PageID(s.ids[id])) {
						got += id
					}
				}
				if got != c.want {
					t.Errorf("open %q, want %q", got, c.want)
				}
			})
		}
	}
}

// The page is edited in the middle of its own input step, so the step has to
// stand losing the element it is working on.
func TestListenerRemovesTheFocusedElement(t *testing.T) {
	for _, el := range []struct{ tag, typ string }{
		{"input", "text"}, {"input", "checkbox"}, {"input", "radio"}, {"input", "file"}, {"input", "color"},
		{"textarea", ""}, {"button", ""}, {"summary", ""}, {"a", ""},
	} {
		for _, typ := range []string{"keydown", "keyup", "beforeinput", "click"} {
			for _, key := range []string{"Enter", "Space"} {
				for _, cancel := range []bool{false, true} {
					t.Run(fmt.Sprint(el.tag, el.typ, "/", typ, "/", key, "/", cancel), func(t *testing.T) {
						_, w, s := show(t, func(s *scripted) {
							s.el("", "details", "d", "open", "")
							s.el("d", el.tag, "x", "type", el.typ, "href", "#x")
							s.on("x", typ, func(e *oneui.Event) {
								drop(s, "x", e)
								if cancel {
									e.PreventDefault()
								}
							})
						})
						focus(t, w, s, "x")
						press(t, w, key)
					})
				}
			}
		}
	}
}
