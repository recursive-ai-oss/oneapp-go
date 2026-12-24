package oneapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// Autofill: the window describes the form the person is in, as the system's
// autofill and password managers need it, and applies what they fill. The hint
// of a field is its autocomplete attribute where that says something, and is
// otherwise inferred as browsers do (HTML, "Autofill").

// AutofillField describes one control of the form that has the focus.
type AutofillField struct {
	// Node is the control.
	Node changeset.NodeID
	// Kind is the input type, "textarea" or "select".
	Kind string
	// Hint says what belongs in the field, in autocomplete tokens such as
	// "username" or "current-password"; "off" asks for no fill.
	Hint string
	// Label is the field's accessible label.
	Label string
	// Secret marks a password; its value is never reported.
	Secret bool
	// Value is the current value, empty for a secret one.
	Value string
	// Length counts the characters of the value.
	Length int
	// Bounds is the control's box in CSS pixels of the window.
	Bounds changeset.Rect
}

// ErrAutofillField is returned by Fill for a node the window has not described.
var ErrAutofillField = errors.New("oneapp: not a field of the described form")

func isControlTag(n *dom.Node) bool {
	switch n.Tag() {
	case "input", "textarea", "select", "button":
		return true
	}
	return false
}

// formOf is the form a control belongs to: the form attribute, else the nearest
// form ancestor, else none.
func (w *Window) formOf(n *dom.Node) *dom.Node {
	if id, ok := attrOf(n, "form"); ok {
		for _, f := range w.elements("form") {
			if v, _ := attrOf(f, "id"); v == id {
				return f
			}
		}
		return nil
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Tag() == "form" {
			return p
		}
	}
	return nil
}

func (w *Window) elements(selector string) []*dom.Node {
	ns, err := w.doc.Ref().QueryAll(selector)
	if err != nil {
		return nil
	}
	return ns
}

// AutofillFields describes the form of the focused control, in document order,
// or nil when the focus is in no form field or the form was just submitted.
// Call it from the UI goroutine.
func (w *Window) AutofillFields() []AutofillField {
	a := w.doc.ActiveElement()
	if a == 0 {
		w.text.submittedSet = false
		return nil
	}
	cur := w.doc.Ref().Node(a)
	if cur == nil || !isControlTag(cur) {
		return nil
	}
	form := w.formOf(cur)
	if w.text.submittedSet {
		if form != nil && w.doc.PageID(form.ID()) == w.text.submitted {
			return nil
		}
		w.text.submittedSet = false
	}
	var controls []*dom.Node
	for _, n := range w.elements("input, textarea, select") {
		if w.formOf(n) != form {
			continue
		}
		t, _ := attrOf(n, "type")
		_, disabled := attrOf(n, "disabled")
		switch strings.ToLower(t) {
		case "hidden", "button", "submit", "reset", "file", "color", "range", "checkbox", "radio", "image":
			continue
		}
		if !disabled {
			controls = append(controls, n)
		}
	}
	passwords := 0
	for _, n := range controls {
		if (textTarget{node: n}).password() {
			passwords++
		}
	}
	p := w.doc.Page()
	var out []AutofillField
	for i, n := range controls {
		kind := n.Tag()
		if kind == "input" {
			kind = "text"
			if t, _ := attrOf(n, "type"); t != "" {
				kind = strings.ToLower(t)
			}
		}
		f := AutofillField{Node: n.ID(), Kind: kind, Secret: kind == "password", Label: w.labelOf(n)}
		ac, _ := attrOf(n, "autocomplete")
		ac = strings.ToLower(strings.TrimSpace(ac))
		next := ""
		if i+1 < len(controls) {
			next, _ = attrOf(controls[i+1], "type")
		}
		switch {
		case ac != "" && ac != "on" && !(ac == "off" && f.Secret):
			f.Hint = ac
		case f.Secret && passwords >= 2:
			f.Hint = "new-password"
		case f.Secret:
			f.Hint = "current-password"
		case strings.EqualFold(next, "password") && (kind == "text" || kind == "email" || kind == "tel"):
			f.Hint = "username"
		case kind == "email" || kind == "tel" || kind == "url":
			f.Hint = kind
		}
		if st, ok := p.State(w.doc.PageID(n.ID())); ok {
			f.Length = utf8.RuneCountInString(st.Value)
			if !f.Secret {
				f.Value = st.Value
			}
		}
		f.Bounds, _ = w.doc.BoundingClientRect(n.ID())
		out = append(out, f)
	}
	return out
}

func (w *Window) labelOf(n *dom.Node) string {
	if v, _ := attrOf(n, "aria-label"); v != "" {
		return v
	}
	id, _ := attrOf(n, "id")
	for _, l := range w.elements("label") {
		if v, _ := attrOf(l, "for"); id != "" && v == id {
			return collapse(l.TextContent())
		}
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Tag() == "label" {
			return collapse(p.TextContent())
		}
	}
	if v, _ := attrOf(n, "placeholder"); v != "" {
		return v
	}
	v, _ := attrOf(n, "name")
	return v
}

// Fill writes a value into a described field as the system's autofill does: the
// value is set, then input and change run on it. Disabled and read-only fields
// are left alone. Call it from the UI goroutine.
func (w *Window) Fill(node changeset.NodeID, value string) error {
	fields := w.AutofillFields()
	if !slices.ContainsFunc(fields, func(f AutofillField) bool { return f.Node == node }) {
		return fmt.Errorf("%w: node %d", ErrAutofillField, node)
	}
	n := w.doc.Ref().Node(node)
	if (textTarget{node: n}).readOnly() {
		return nil
	}
	p := w.doc.Page()
	id := w.doc.PageID(node)
	p.SetValue(id, value)
	p.SetAutofilled(id, true)
	for _, typ := range []string{"input", "change"} {
		p.DispatchEvent(id, &onerender.Event{Type: typ, Bubbles: true})
	}
	w.repaint()
	return nil
}
