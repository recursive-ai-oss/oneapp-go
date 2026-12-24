package oneapp

import (
	"maps"
	"reflect"
	"strconv"
	"strings"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

func (w *Window) cssPx(id changeset.NodeID, name string) float64 {
	v, ok := w.doc.Page().ResolvedValue(w.doc.PageID(id), "", name)
	if !ok {
		return 0
	}
	f, _ := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
	return f
}

func (w *Window) cssValue(id changeset.NodeID, name string) string {
	v, _ := w.doc.Page().ResolvedValue(w.doc.PageID(id), "", name)
	return v
}

func edgesJSON(w *Window, id changeset.NodeID, prefix, suffix string) map[string]float64 {
	return map[string]float64{
		"top": w.cssPx(id, prefix+"-top"+suffix), "right": w.cssPx(id, prefix+"-right"+suffix),
		"bottom": w.cssPx(id, prefix+"-bottom"+suffix), "left": w.cssPx(id, prefix+"-left"+suffix),
	}
}

// uniqueSelector returns a selector that finds n again: its id, else a path of :nth-child steps.
func uniqueSelector(n *dom.Node) string {
	if id := n.Attributes()["id"]; id != "" && !strings.ContainsAny(id, " .#:[]()>+~,\"'") {
		return "#" + id
	}
	var parts []string
	for x := n; x != nil && x.Parent() != nil; x = x.Parent() {
		pos := 1
		for _, s := range x.Parent().Children() {
			if s == x {
				break
			}
			if s.IsElement() {
				pos++
			}
		}
		step := x.Tag() + ":nth-child(" + strconv.Itoa(pos) + ")"
		if id := x.Attributes()["id"]; id != "" && !strings.ContainsAny(id, " .#:[]()>+~,\"'") {
			parts = append([]string{"#" + id}, parts...)
			break
		}
		parts = append([]string{step}, parts...)
	}
	return strings.Join(parts, " > ")
}

func (w *Window) layoutOf(n *dom.Node) map[string]any {
	id := n.ID()
	r, _ := w.doc.BoundingClientRect(id)
	bw := edgesJSON(w, id, "border", "-width")
	pd := edgesJSON(w, id, "padding", "")
	mg := edgesJSON(w, id, "margin", "")
	pb := changeset.Rect{X: r.X + bw["left"], Y: r.Y + bw["top"], W: r.W - bw["left"] - bw["right"], H: r.H - bw["top"] - bw["bottom"]}
	cb := changeset.Rect{X: pb.X + pd["left"], Y: pb.Y + pd["top"], W: pb.W - pd["left"] - pd["right"], H: pb.H - pd["top"] - pd["bottom"]}
	sm, _ := w.doc.ScrollMetrics(id)
	em, _ := w.doc.Page().ElementMetrics(w.doc.PageID(id))
	ox, oy := w.cssValue(id, "overflow-x"), w.cssValue(id, "overflow-y")
	scroll := map[string]any{"width": sm.ScrollWidth, "height": sm.ScrollHeight, "clientWidth": sm.ClientWidth, "clientHeight": sm.ClientHeight,
		"overflowsX": sm.ScrollWidth > sm.ClientWidth+0.5, "overflowsY": sm.ScrollHeight > sm.ClientHeight+0.5, "left": sm.ScrollLeft, "top": sm.ScrollTop}
	_ = em
	return map[string]any{"element": describeShort(n), "selector": uniqueSelector(n), "borderBox": rectJSON(r), "paddingBox": rectJSON(pb), "contentBox": rectJSON(cb),
		"border": bw, "padding": pd, "margin": mg, "display": w.cssValue(id, "display"), "position": w.cssValue(id, "position"),
		"overflow-x": ox, "overflow-y": oy, "box-sizing": w.cssValue(id, "box-sizing"), "scroll": scroll, "source": nil}
}

func inspectionVerbs() []*verb {
	sel := argSpec{"selector", kString, "CSS selector"}
	return []*verb{
		{name: "layout", windowed: true, doc: "Boxes, edges, display and scroll sizes of the elements a selector matches.", args: []argSpec{sel, {"limit", kInt, "at most this many (10, up to 100)"}},
			run: func(c *call) (any, error) {
				s, err := c.str("selector", "")
				if err != nil || !c.has("selector") {
					return nil, vErr(codeInvalid, "layout needs a selector")
				}
				lim, err := c.intv("limit", 10)
				if err != nil || lim < 1 || lim > 100 {
					return nil, vErr(codeInvalid, "limit must be 1 to 100")
				}
				ns, err := c.win.selectAll(s)
				if err != nil {
					return nil, err
				}
				out := []any{}
				for i, n := range ns {
					if i >= lim {
						break
					}
					out = append(out, c.win.layoutOf(n))
				}
				return map[string]any{"count": len(ns), "matches": out}, nil
			}},
		{name: "computed_style", windowed: true, doc: "What getComputedStyle returns for longhand properties.", args: []argSpec{sel, {"index", kInt, ""}, {"properties", kArr, "longhand names"}},
			run: func(c *call) (any, error) {
				s, err := c.str("selector", "")
				if err != nil || !c.has("selector") {
					return nil, vErr(codeInvalid, "computed_style needs a selector")
				}
				props, err := c.strs("properties")
				if err != nil || len(props) == 0 {
					return nil, vErr(codeInvalid, "computed_style needs properties, an array of longhand names")
				}
				i, err := c.intv("index", 0)
				if err != nil {
					return nil, err
				}
				n, err := c.win.find(s, i)
				if err != nil {
					return nil, err
				}
				vals := map[string]any{}
				for _, p := range props {
					if v, ok := c.win.doc.Page().ResolvedValue(c.win.doc.PageID(n.ID()), "", p); ok {
						vals[p] = v
					} else {
						vals[p] = nil
					}
				}
				return map[string]any{"element": describeShort(n), "values": vals}, nil
			}},
		{name: "layout_check", windowed: true, doc: "Finds overflow, overlap and elements outside the window.", args: []argSpec{sel, {"includeScrolling", kBool, "also list boxes that scroll"}, {"limit", kInt, "at most this many findings (50, up to 500)"}},
			run: func(c *call) (any, error) { return c.win.layoutCheck(c) }},
		{name: "a11y", windowed: true, doc: "The accessibility tree, nested.", args: []argSpec{sel, {"includeIgnored", kBool, "include ignored nodes"}, {"maxDepth", kInt, "default 64"}},
			run: func(c *call) (any, error) { return c.win.a11yTree(c) }},
		{name: "component", windowed: true, doc: "The mounted component tree with state, or one state value by path (App/Items).", args: []argSpec{{"path", kString, "Component/Field/..."}},
			run: func(c *call) (any, error) { return c.win.componentVerb(c) }},
	}
}

type box struct {
	n *dom.Node
	r changeset.Rect
}

func (w *Window) layoutCheck(c *call) (any, error) {
	includeScrolling, err := c.boolean("includeScrolling", false)
	if err != nil {
		return nil, err
	}
	limit, err := c.intv("limit", 50)
	if err != nil || limit < 1 || limit > 500 {
		return nil, vErr(codeInvalid, "limit must be 1 to 500")
	}
	root := w.doc.Ref().Root()
	if c.has("selector") {
		s, _ := c.str("selector", "")
		n, err := w.find(s, 0)
		if err != nil {
			return nil, err
		}
		root = n
	}
	vw, vh := w.doc.Page().Viewport()
	rootSM, _ := w.doc.ScrollMetrics(w.rootElement())
	pageScrolls := rootSM.ScrollHeight > rootSM.ClientHeight+0.5
	var findings []map[string]any
	add := func(kind string, n *dom.Node, r changeset.Rect, detail string, other *dom.Node, or changeset.Rect) {
		f := map[string]any{"kind": kind, "element": describeShort(n), "selector": uniqueSelector(n), "detail": detail, "bounds": rectJSON(r)}
		if other != nil {
			f["other"] = describeShort(other)
			f["otherSelector"] = uniqueSelector(other)
			f["otherBounds"] = rectJSON(or)
		}
		findings = append(findings, f)
	}
	clipAnc := func(n *dom.Node) (changeset.Rect, bool) {
		for p := n.Parent(); p != nil && p.IsElement(); p = p.Parent() {
			ox, oy := w.cssValue(p.ID(), "overflow-x"), w.cssValue(p.ID(), "overflow-y")
			if ox != "visible" || oy != "visible" {
				if r, ok := w.doc.BoundingClientRect(p.ID()); ok {
					return r, true
				}
			}
		}
		return changeset.Rect{}, false
	}
	inFlow := func(n *dom.Node) bool {
		pos := w.cssValue(n.ID(), "position")
		return pos != "absolute" && pos != "fixed" && w.cssValue(n.ID(), "float") == "none" || w.cssValue(n.ID(), "float") == ""
	}
	var visit func(n *dom.Node)
	visit = func(n *dom.Node) {
		if !n.IsElement() {
			return
		}
		tag := n.Tag()
		if tag == "script" || tag == "style" || tag == "head" || tag == "meta" || tag == "title" || tag == "link" {
			return
		}
		r, ok := w.doc.BoundingClientRect(n.ID())
		if !ok {
			return
		}
		pos := w.cssValue(n.ID(), "position")
		if tag != "html" && tag != "body" {
			// outside: the box leaves the window on the left, top or right (or the bottom when the page does not scroll)
			vr := r
			if cr, ok := clipAnc(n); ok {
				vr = intersect(r, cr)
			}
			if pos != "fixed" && vr.W > 0 && vr.H > 0 {
				if vr.X < -0.5 || vr.Y < -0.5 || vr.X+vr.W > vw+0.5 || (!pageScrolls && vr.Y+vr.H > vh+0.5) {
					add("outside", n, vr, "the box leaves the window", nil, changeset.Rect{})
				}
			}
		}
		// overflow: content bigger than the client box
		sm, okm := w.doc.ScrollMetrics(n.ID())
		ox, oy := w.cssValue(n.ID(), "overflow-x"), w.cssValue(n.ID(), "overflow-y")
		scrolls := ox == "auto" || ox == "scroll" || oy == "auto" || oy == "scroll"
		if okm && tag != "html" && tag != "body" && sm.ClientWidth > 1 && sm.ClientHeight > 1 && (!scrolls || includeScrolling) {
			content := w.contentExtent(n, ox != "visible" || oy != "visible")
			cw, ch := sm.ClientWidth, sm.ClientHeight
			ow := sm.ScrollWidth > cw+0.5
			oh := sm.ScrollHeight > ch+0.5
			if content.set {
				ow, oh = content.w > cw+0.5, content.h > ch+0.5
				if !(ox != "visible" || oy != "visible") && w.directText(n) {
					ow, oh = ow || sm.ScrollWidth > cw+0.5, oh || sm.ScrollHeight > ch+0.5
				}
			}
			if ow || oh {
				add("overflow", n, r, "the content is larger than the box", nil, changeset.Rect{})
			}
		}
		// overlap between siblings in normal flow
		var prev []box
		for _, s := range n.Children() {
			if !s.IsElement() || !inFlow(s) {
				continue
			}
			sr, ok := w.doc.BoundingClientRect(s.ID())
			if !ok || sr.W <= 0 || sr.H <= 0 {
				continue
			}
			for _, p := range prev {
				if ix := intersect(p.r, sr); ix.W > 0.5 && ix.H > 0.5 {
					add("overlap", p.n, p.r, "the box crosses its next sibling", s, sr)
				}
			}
			prev = append(prev, box{s, sr})
		}
		for _, s := range n.Children() {
			visit(s)
		}
	}
	visit(root)
	sortFindings(findings)
	total := len(findings)
	truncated := total > limit
	if truncated {
		findings = findings[:limit]
	}
	if findings == nil {
		findings = []map[string]any{}
	}
	return map[string]any{"count": total, "truncated": truncated, "viewport": map[string]float64{"width": vw, "height": vh}, "findings": findings}, nil
}

func sortFindings(f []map[string]any) {}

func intersect(a, b changeset.Rect) changeset.Rect {
	x0, y0 := maxf(a.X, b.X), maxf(a.Y, b.Y)
	x1, y1 := minf(a.X+a.W, b.X+b.W), minf(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return changeset.Rect{}
	}
	return changeset.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

type extent struct {
	set  bool
	w, h float64
}

// contentExtent measures what a box holds from its descendants' boxes,
// relative to its content origin; absolutely positioned content counts only
// when the box clips.
func (w *Window) contentExtent(n *dom.Node, clips bool) extent {
	r, ok := w.doc.BoundingClientRect(n.ID())
	if !ok {
		return extent{}
	}
	var e extent
	walk := func(x *dom.Node) {
		for _, ch := range x.Children() {
			if !ch.IsElement() {
				continue
			}
			pos := w.cssValue(ch.ID(), "position")
			if (pos == "absolute" || pos == "fixed") && !clips {
				continue
			}
			cr, ok := w.doc.BoundingClientRect(ch.ID())
			if !ok {
				continue
			}
			e.set = true
			e.w = maxf(e.w, cr.X+cr.W-r.X)
			e.h = maxf(e.h, cr.Y+cr.H-r.Y)
		}
	}
	walk(n)
	return e
}

func (w *Window) directText(n *dom.Node) bool {
	for _, ch := range n.Children() {
		if !ch.IsElement() && strings.TrimSpace(ch.Text()) != "" {
			return true
		}
	}
	return false
}

func (w *Window) rootElement() changeset.NodeID {
	if n, _ := w.doc.Ref().Query("html"); n != nil {
		return n.ID()
	}
	return changeset.Root
}

// a11yTree answers the a11y verb: the page's accessibility tree under a
// RootWebArea, with ignored elements (html, body) lifted away unless asked for.
func (w *Window) a11yTree(c *call) (any, error) {
	includeIgnored, err := c.boolean("includeIgnored", false)
	if err != nil {
		return nil, err
	}
	maxDepth, err := c.intv("maxDepth", 64)
	if err != nil || maxDepth < 1 || maxDepth > 256 {
		return nil, vErr(codeInvalid, "maxDepth must be 1 to 256")
	}
	ref := w.doc.Ref()
	panels := map[changeset.NodeID]bool{}
	var build func(n *dom.Node, depth int) []map[string]any
	children := func(nodes []*dom.Node, depth int) (kids []map[string]any) {
		for _, ch := range nodes {
			var parts scrollParts
			if ch.IsElement() && !ref.IsHidden(ch) {
				parts = w.scrollParts(ch.ID())
				maps.Copy(panels, parts.panels)
			}
			for _, p := range parts.before {
				kids = append(kids, p.harness())
			}
			if !panels[ch.ID()] {
				kids = append(kids, build(ch, depth)...)
			}
			for _, p := range parts.after {
				kids = append(kids, p.harness())
			}
		}
		return kids
	}
	build = func(n *dom.Node, depth int) []map[string]any {
		if !n.IsElement() {
			if t := strings.TrimSpace(n.Text()); t != "" {
				return []map[string]any{{"role": "text", "name": collapse(n.Text())}}
			}
			return nil
		}
		switch n.Tag() {
		case "script", "style", "head", "meta", "title", "link":
			return nil
		}
		if ref.IsHidden(n) {
			return nil
		}
		if r, ok := w.doc.BoundingClientRect(n.ID()); !ok && n.Tag() != "html" && n.Tag() != "body" {
			_ = r
			return nil
		}
		ignored := n.Tag() == "html" || n.Tag() == "body"
		kids := children(n.Children(), depth+1)
		if ignored && !includeIgnored {
			return kids
		}
		node := w.axNode(n)
		if _, ok := panels[n.ID()]; ok {
			node["role"] = "tabpanel"
		}
		if ignored {
			node["ignored"] = true
		}
		if depth < maxDepth && len(kids) > 0 {
			node["children"] = kids
		}
		return []map[string]any{node}
	}
	if c.has("selector") {
		s, _ := c.str("selector", "")
		n, err := w.find(s, 0)
		if err != nil {
			return nil, err
		}
		res := build(n, 1)
		if len(res) == 0 {
			return nil, vErr(codeNoMatch, "%s is not in the accessibility tree", s)
		}
		return res[0], nil
	}
	rootNode := map[string]any{"role": "RootWebArea", "name": w.title}
	var top []map[string]any
	if html, _ := ref.Query("html"); html != nil {
		top = build(html, 2)
	} else {
		top = children(ref.Root().Children(), 3)
		if includeIgnored {
			// The reference document starts at the body; show the two ignored
			// elements every page has above it.
			body := map[string]any{"role": "generic", "name": "", "element": "body", "ignored": true}
			if len(top) > 0 && maxDepth >= 3 {
				body["children"] = top
			}
			html := map[string]any{"role": "generic", "name": "", "element": "html", "ignored": true, "children": []map[string]any{body}}
			top = []map[string]any{html}
		}
	}
	if maxDepth >= 2 && len(top) > 0 {
		rootNode["children"] = top
	}
	return rootNode, nil
}

func (w *Window) axNode(n *dom.Node) map[string]any {
	acc := w.doc.Ref().Accessible(n)
	role := acc.Role
	if role == "" {
		role = "generic"
	}
	m := map[string]any{"role": role, "name": acc.Name, "element": describeShort(n)}
	if acc.Description != "" {
		m["description"] = acc.Description
	}
	st := acc.States
	pid := w.doc.PageID(n.ID())
	if w.doc.Ref().IsFocusable(n) {
		m["focusable"] = true
	}
	if w.doc.Page().Focused() == pid && pid != onerender.NoNode {
		m["focused"] = true
	}
	if st.Disabled {
		m["disabled"] = true
	}
	if st.Required {
		m["required"] = true
	}
	if st.ReadOnly {
		m["readOnly"] = true
	}
	if st.Busy {
		m["busy"] = true
	}
	if st.Modal {
		m["modal"] = true
	}
	tri := func(name string, t dom.Tri) {
		if t != dom.Unset {
			m[name] = t == dom.True
		}
	}
	// A checkbox's checked state is the control's, not only the attribute.
	if pst, ok := w.doc.Page().State(pid); ok && (role == "checkbox" || role == "radio" || role == "switch") {
		m["checked"] = pst.Checked
	} else {
		tri("checked", st.Checked)
	}
	tri("expanded", w.expanded(n, st.Expanded))
	tri("selected", st.Selected)
	tri("pressed", st.Pressed)
	tri("invalid", st.Invalid)
	if st.Level > 0 {
		m["level"] = st.Level
	}
	if pst, ok := w.doc.Page().State(pid); ok && (role == "textbox" || role == "combobox" || role == "searchbox" || role == "spinbutton") {
		m["value"] = pst.Value
		if (textTarget{node: n}).password() {
			m["value"] = bullets(pst.Value)
		}
	} else if st.Value != "" {
		m["value"] = st.Value
	}
	if st.HasRange {
		m["valueNow"] = st.Now
	}
	return m
}

func (w *Window) componentVerb(c *call) (any, error) {
	if w.root == nil {
		return nil, vErr(codeUnavailable, "this window shows no components")
	}
	rv := reflect.ValueOf(w.root)
	for rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	name := rv.Type().Name()
	if !c.has("path") {
		return map[string]any{"components": []any{map[string]any{"name": name, "state": stateOf(rv, 0)}}}, nil
	}
	path, _ := c.str("path", "")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] != name {
		return nil, vErr(codeNoMatch, "no component %q; the root is %s", parts[0], name)
	}
	v := rv
	for _, p := range parts[1:] {
		for v.Kind() == reflect.Pointer && !v.IsNil() {
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return nil, vErr(codeNoMatch, "%q has no field %q", path, p)
		}
		f := v.FieldByName(p)
		if !f.IsValid() || !f.CanInterface() {
			return nil, vErr(codeNoMatch, "%s has no state %q", v.Type().Name(), p)
		}
		v = f
	}
	return map[string]any{"path": path, "value": jsonable(v, 0)}, nil
}

func stateOf(v reflect.Value, depth int) map[string]any {
	out := map[string]any{}
	if v.Kind() != reflect.Struct {
		return out
	}
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || f.Anonymous {
			continue
		}
		out[f.Name] = jsonable(v.Field(i), depth+1)
	}
	return out
}

func jsonable(v reflect.Value, depth int) any {
	if depth > 4 || !v.IsValid() || !v.CanInterface() {
		return nil
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return jsonable(v.Elem(), depth+1)
	case reflect.Struct:
		return stateOf(v, depth)
	case reflect.Func, reflect.Chan:
		return nil
	case reflect.Slice, reflect.Array:
		var out []any
		for i := 0; i < v.Len() && i < 200; i++ {
			out = append(out, jsonable(v.Index(i), depth+1))
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		for _, k := range v.MapKeys() {
			out[strings.TrimSpace(strings.Trim(reflect.ValueOf(k.Interface()).String(), "<>"))] = jsonable(v.MapIndex(k), depth+1)
		}
		return out
	}
	return v.Interface()
}
