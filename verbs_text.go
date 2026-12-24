package oneapp

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// textVerbs are the harness verbs for selection, find, spelling, the edit menu,
// autofill and fonts.
func textVerbs() []*verb {
	sel := argSpec{"selector", kString, "CSS selector"}
	idx := argSpec{"index", kInt, "the nth match (default 0)"}
	return []*verb{
		{name: "selection", windowed: true, doc: "Reads or sets the page's text selection.", args: []argSpec{{"action", kString, "get, select, all or clear"},
			sel, idx, {"text", kString, "select this text"}, {"occurrence", kInt, "which match of text (default 0)"}}, run: selectionVerb},
		{name: "find", windowed: true, doc: "Drives the find bar: {open, query, count, active}.", args: []argSpec{{"query", kString, "open and search"},
			{"step", kString, "next or previous"}, {"close", kBool, "close the bar"}}, run: findVerb},
		{name: "spelling", windowed: true, doc: "The misspelled words the window marks; replace puts text in place of the first marked word.",
			args: []argSpec{sel, {"word", kString, "the marked word to replace"}, {"replace", kString, "the replacement"}}, run: spellingVerb},
		{name: "edit_menu", windowed: true, doc: "The edit menu and selection handles; choose picks a row.", args: []argSpec{{"action", kString, "get or choose"},
			{"item", kString, "the row's label"}}, run: editMenuVerb},
		{name: "long_press", windowed: true, async: true, doc: "A finger rests on an element or point and lifts.",
			args: []argSpec{sel, idx, {"x", kNum, "CSS px"}, {"y", kNum, "CSS px"}, {"holdMs", kInt, "how long it rests"}},
			run:  func(c *call) (any, error) { return c.app.longPressVerb(c) }},
		{name: "autofill", windowed: true, doc: "What the window has described to autofill.", run: autofillVerb},
		{name: "autofill_fill", windowed: true, doc: "Fills a described field as the system's autofill does.",
			args: []argSpec{{"id", kAny, "field id"}, sel, idx, {"text", kString, "the value"}}, run: autofillFillVerb},
		{name: "fonts", windowed: true, doc: "Which font draws each run of an element's text.",
			args: []argSpec{sel, idx, {"text", kString, "shape this instead"}, {"family", kString, "font-family"}, {"lang", kString, "language"}}, run: fontsVerb},
	}
}

func (c *call) element() (*dom.Node, error) {
	s, err := c.str("selector", "")
	if err != nil {
		return nil, err
	}
	i, err := c.intv("index", 0)
	if err != nil {
		return nil, err
	}
	return c.win.find(s, i)
}

// textNodes lists the text nodes under n in document order.
func textNodes(n *dom.Node, out []*dom.Node) []*dom.Node {
	if !n.IsElement() {
		return append(out, n)
	}
	switch n.Tag() {
	case "script", "style", "head", "template":
		return out
	}
	for _, c := range n.Children() {
		out = textNodes(c, out)
	}
	return out
}

func selectionVerb(c *call) (any, error) {
	w := c.win
	p := w.doc.Page()
	action, err := c.str("action", "get")
	if err != nil {
		return nil, err
	}
	switch action {
	case "get":
	case "all":
		p.SelectAll()
	case "clear":
		p.ClearSelection()
	case "select":
		text, err := c.str("text", "")
		if err != nil {
			return nil, err
		}
		root := w.doc.Ref().Root()
		if c.has("selector") {
			if root, err = c.element(); err != nil {
				return nil, err
			}
		}
		if text == "" {
			if !c.has("selector") {
				return nil, vErr(codeInvalid, "select needs a selector or text")
			}
			p.SelectNodeContents(w.doc.PageID(root.ID()))
			break
		}
		want, err := c.intv("occurrence", 0)
		if err != nil {
			return nil, err
		}
		found := false
	search:
		for _, n := range textNodes(root, nil) {
			s := n.Text()
			for at := 0; ; {
				i := strings.Index(s[at:], text)
				if i < 0 {
					break
				}
				at += i
				if want == 0 {
					id := w.doc.PageID(n.ID())
					from := utf16Len(s[:at])
					found = p.SetSelection(onerender.TextPosition{Node: id, Offset: from}, onerender.TextPosition{Node: id, Offset: from + utf16Len(text)})
					break search
				}
				want--
				at += len(text)
			}
		}
		if !found {
			return nil, vErr(codeNoMatch, "no text %q", text)
		}
	default:
		return nil, vErr(codeInvalid, "action must be get, select, all or clear")
	}
	w.repaint()
	w.app.settle()
	res := map[string]any{"text": p.SelectedText(), "collapsed": true, "backward": false, "anchor": nil, "focus": nil}
	anchor, focus, ok := p.Selection()
	if !ok {
		return res, nil
	}
	point := func(t onerender.TextPosition) map[string]any {
		name := ""
		if n := w.domNode(t.Node); n != nil {
			if !n.IsElement() && n.Parent() != nil {
				n = n.Parent()
			}
			name = describeShort(n)
		}
		return map[string]any{"node": name, "offset": t.Offset}
	}
	res["anchor"], res["focus"] = point(anchor), point(focus)
	res["collapsed"] = anchor == focus
	if start, _, ok := p.SelectionRange(); ok {
		res["backward"] = anchor != focus && start != anchor
	}
	return res, nil
}

func findVerb(c *call) (any, error) {
	w := c.win
	closing, err := c.boolean("close", false)
	if err != nil {
		return nil, err
	}
	step, err := c.str("step", "")
	if err != nil {
		return nil, err
	}
	if step != "" && step != "next" && step != "previous" {
		return nil, vErr(codeInvalid, "step must be next or previous")
	}
	if c.has("query") {
		q, err := c.str("query", "")
		if err != nil {
			return nil, err
		}
		w.openFind()
		if w.text.find != nil {
			w.findSet(w.text.find, q)
		}
	}
	if step != "" && w.text.find != nil {
		w.findStep(w.text.find, step == "next")
	}
	if closing {
		w.closeFind()
	}
	w.app.settle()
	count, active := w.findStatus()
	res := map[string]any{"open": w.text.find != nil, "query": "", "count": count, "active": active}
	if w.text.find != nil {
		res["query"] = w.text.find.query
	}
	return res, nil
}

func spellingVerb(c *call) (any, error) {
	w := c.win
	p := w.doc.Page()
	if c.has("replace") {
		word, err := c.str("word", "")
		if err != nil {
			return nil, err
		}
		with, err := c.str("replace", "")
		if err != nil {
			return nil, err
		}
		done := false
		for _, mw := range w.misspellings() {
			if mw.m.Text == word {
				done = p.ReplaceMisspelling(mw.m, with)
				break
			}
		}
		if !done {
			return nil, vErr(codeNoMatch, "no marked word %q", word)
		}
		w.repaint()
		w.app.settle()
	}
	var under *dom.Node
	if c.has("selector") {
		n, err := c.element()
		if err != nil {
			return nil, err
		}
		under = n
	}
	var words []markedWord
	for _, mw := range w.misspellings() {
		if under == nil || under == mw.node || under.Contains(mw.node) {
			words = append(words, mw)
		}
	}
	boxes := w.misspellingBoxes(words)
	list := []map[string]any{}
	for i, mw := range words {
		list = append(list, map[string]any{"word": mw.m.Text, "element": describeShort(mw.node),
			"x": boxes[i].X, "y": boxes[i].Y, "width": boxes[i].W, "height": boxes[i].H})
	}
	st := w.app.SpellcheckStatus()
	return map[string]any{"state": st.State, "language": st.Language, "reason": st.Reason, "misspelled": list}, nil
}

// editState is the edit_menu verb's answer.
func (w *Window) editState() map[string]any {
	t := w.focusedTarget()
	if w.text.handles {
		t = w.text.touch.target
	} else if w.menuOpen() && w.text.menu.target.kind != "" {
		t = w.text.menu.target
	}
	if t.kind == "none" && w.doc.Page().SelectedText() != "" {
		t.kind = "text"
	}
	res := map[string]any{"kind": t.kind, "selectedText": "", "menuOpen": w.menuOpen(), "source": "drawn", "menuKind": "",
		"items": []map[string]any{}, "handlesShown": false}
	if t.kind != "none" {
		res["selectedText"] = w.selectedText(t)
	}
	if w.menuOpen() {
		if w.text.menu.popup == nil {
			res["source"] = "native"
		}
		if w.text.menu.picture {
			res["kind"] = "image"
		}
		items := []map[string]any{}
		for _, r := range w.text.menu.rows {
			items = append(items, map[string]any{"label": r.label, "enabled": !r.disabled, "shortcut": r.shortcut})
		}
		res["items"], res["menuKind"] = items, w.text.menu.kind
	}
	if w.text.handles {
		if start, end, ok := w.handlePoints(); ok {
			point := func(h handlePoint) map[string]any { return map[string]any{"x": h.X, "y": h.Y, "height": h.H} }
			res["handlesShown"], res["start"], res["end"] = true, point(start), point(end)
		}
	}
	return res
}

func editMenuVerb(c *call) (any, error) {
	w := c.win
	action, err := c.str("action", "get")
	if err != nil {
		return nil, err
	}
	w.app.settle()
	switch action {
	case "get":
	case "choose":
		item, err := c.str("item", "")
		if err != nil {
			return nil, err
		}
		if !w.menuOpen() {
			return nil, vErr("no_menu", "no edit menu is open")
		}
		for _, r := range w.text.menu.rows {
			if !strings.EqualFold(r.label, item) {
				continue
			}
			if r.disabled {
				return nil, vErr("disabled", "%q is greyed out", r.label)
			}
			w.closeMenu()
			r.run()
			w.repaint()
			w.app.settle()
			return w.editState(), nil
		}
		return nil, vErr(codeNoMatch, "no row %q in the menu", item)
	default:
		return nil, vErr(codeInvalid, "action must be get or choose")
	}
	return w.editState(), nil
}

func (a *App) longPressVerb(c *call) (any, error) {
	hold, err := c.intv("holdMs", int(longPressHold/time.Millisecond))
	if err != nil || hold < 0 || hold > 60000 {
		return nil, vErr(codeInvalid, "holdMs must be 0 to 60000")
	}
	var x, y float64
	var el *dom.Node
	var terr error
	w := c.win
	if err := a.Do(context.Background(), func() {
		x, y, el, terr = c.target()
		if terr == nil {
			w.injector().TouchDown(w.plat, 1, float32(x), float32(y))
			a.settle()
		}
	}); err != nil {
		return nil, err
	}
	if terr != nil {
		return nil, terr
	}
	time.Sleep(time.Duration(hold) * time.Millisecond)
	_ = a.Do(context.Background(), a.settle)
	var res map[string]any
	if err := a.Do(context.Background(), func() {
		w.injector().TouchUp(w.plat, 1, float32(x), float32(y))
		a.settle()
		res = map[string]any{"at": map[string]float64{"x": x, "y": y}, "edit": w.editState()}
		if el != nil {
			res["element"] = w.describe(el)
		}
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// fieldJSON is a field as the harness reports it; its id is its place among the
// described fields, from 1.
func (w *Window) fieldJSON(f AutofillField, id int) map[string]any {
	n := w.doc.Ref().Node(f.Node)
	var value any = f.Value
	if f.Secret {
		value = nil
	}
	return map[string]any{"id": id, "element": describeShort(n), "kind": f.Kind, "hint": f.Hint, "label": f.Label, "secret": f.Secret,
		"visible": f.Bounds.W > 0 && f.Bounds.H > 0, "x": f.Bounds.X, "y": f.Bounds.Y, "width": f.Bounds.W, "height": f.Bounds.H,
		"value": value, "valueLength": f.Length}
}

func autofillVerb(c *call) (any, error) {
	w := c.win
	focused := w.doc.ActiveElement()
	fields := []map[string]any{}
	var focusedID any
	for i, f := range w.AutofillFields() {
		fields = append(fields, w.fieldJSON(f, i+1))
		if f.Node == focused {
			focusedID = i + 1
		}
	}
	res := map[string]any{"support": []string{"fill"}, "note": "password managers reach the window through accessibility",
		"open": len(fields) > 0, "fields": fields}
	res["focusedId"] = focusedID
	return res, nil
}

func autofillFillVerb(c *call) (any, error) {
	w := c.win
	text, err := c.str("text", "")
	if err != nil {
		return nil, err
	}
	var node changeset.NodeID
	if c.has("selector") {
		n, err := c.element()
		if err != nil {
			return nil, err
		}
		node = n.ID()
	} else {
		id, err := c.intv("id", 0)
		if err != nil {
			return nil, err
		}
		fields := w.AutofillFields()
		if id < 1 || id > len(fields) {
			return nil, vErr(codeNoMatch, "no described field has the id %d", id)
		}
		node = fields[id-1].Node
	}
	if err := w.Fill(node, text); err != nil {
		return nil, vErr(codeNoMatch, "%v", err)
	}
	w.app.settle()
	for i, f := range w.AutofillFields() {
		if f.Node == node {
			return w.fieldJSON(f, i+1), nil
		}
	}
	return nil, vErr(codeNoMatch, "the field is no longer described")
}

// fontRun is one shaped run as the fonts verb reports it.
type fontRun struct {
	Text      string `json:"text"`
	Family    string `json:"family"`
	Installed bool   `json:"installed"`
}

func fontsVerb(c *call) (any, error) {
	w := c.win
	var el *dom.Node
	if c.has("selector") {
		n, err := c.element()
		if err != nil {
			return nil, err
		}
		el = n
	}
	text, err := c.str("text", "")
	if err != nil {
		return nil, err
	}
	family, _ := c.str("family", "")
	lang, _ := c.str("lang", "")
	if el != nil {
		if family == "" {
			family, _ = w.doc.Page().ResolvedValue(w.doc.PageID(el.ID()), "", "font-family")
		}
		for n := el; n != nil && lang == ""; n = n.Parent() {
			lang, _ = attrOf(n, "lang")
		}
	}
	if el == nil && text == "" {
		return nil, vErr(codeInvalid, "give a selector or text")
	}

	// The element's runs are read from the page's painting; other text is
	// painted on a page of its own with the same fonts.
	page := w.doc.Page()
	inside := func(id onerender.NodeID) bool {
		n := w.domNode(id)
		return n != nil && (n == el || el.Contains(n))
	}
	if text != "" || c.has("family") || c.has("lang") {
		if text == "" {
			text = el.TextContent()
		}
		if utf8.RuneCountInString(text) > 10000 {
			return nil, vErr(codeInvalid, "text is too long")
		}
		page = onerender.NewPage(onerender.Options{Width: 4000, Height: 4000, Fonts: w.fontSet})
		html := `<!DOCTYPE html><p style="font-family:` + escapeHTML(family) + `" lang="` + escapeHTML(lang) + `">` + escapeHTML(text) + `</p>`
		doc, err := onehtml.ParseBytes([]byte(html), onehtml.WithDefaultEncoding("utf-8"))
		if err == nil {
			err = page.LoadDocument(doc)
		}
		if err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
		inside = func(onerender.NodeID) bool { return true }
	}
	l := onerender.NewDisplayList()
	if err := page.Paint(l, onerender.PaintOptions{}); err != nil {
		return nil, vErr(codeInternal, "%v", err)
	}
	w.repaint()
	runs := []fontRun{}
	missing := 0
	sys := w.app.systemFonts()
	for i, it := range l.All() {
		if it.Kind != onerender.ItemGlyphRun || !inside(it.Node) {
			continue
		}
		r := l.RunOf(i)
		if r == nil || r.Face == nil || r.Shadow {
			continue
		}
		ids, _, _, _ := l.GlyphsOf(i)
		for _, g := range ids {
			if g == 0 {
				missing++
			}
		}
		name := r.Face.Family
		if r.Face.Face != nil {
			name = r.Face.Face.Family()
		}
		runs = append(runs, fontRun{Text: r.Text, Family: name, Installed: sys != nil && sys.Installed(name)})
	}
	return map[string]any{"systemFonts": sys != nil, "family": family, "lang": lang, "missing": missing, "runs": runs}, nil
}
