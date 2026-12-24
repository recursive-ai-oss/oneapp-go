package oneapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/oneapp/internal/updhook"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// settle runs what input started: queued platform events reach the pages,
// due timers fire and changed windows draw, as the loop would on its next turns.
func (a *App) settle() {
	defer a.enterUI()()
	for i := 0; i < 8; i++ {
		a.pumpEvents()
		a.runPosts()
		a.sched.runDue(time.Now())
		a.frames()
		busy := false
		for _, w := range a.windows {
			if !w.closed && w.needsFrame() {
				busy = true
			}
		}
		if !busy {
			break
		}
	}
}

func rectJSON(r changeset.Rect) map[string]float64 {
	return map[string]float64{"x": r.X, "y": r.Y, "width": r.W, "height": r.H}
}

func (w *Window) selectAll(sel string) ([]*dom.Node, error) {
	ns, err := w.doc.Ref().QueryAll(sel)
	if err != nil {
		return nil, vErr(codeInvalid, "selector %q: %v", sel, err)
	}
	return ns, nil
}

func (w *Window) find(sel string, idx int) (*dom.Node, error) {
	ns, err := w.selectAll(sel)
	if err != nil {
		return nil, err
	}
	if idx < 0 || idx >= len(ns) {
		return nil, vErr(codeNoMatch, "no element matches %q at index %d (%d match)", sel, idx, len(ns))
	}
	return ns[idx], nil
}

// visibleText is the text of a subtree as a reader sees it: runs of white
// space collapse to one space, and every element that is not inline (CSS
// display other than inline) starts a new run, so adjacent blocks and buttons
// do not run together.
func (w *Window) visibleText(root *dom.Node) string {
	var sb strings.Builder
	var walk func(n *dom.Node)
	walk = func(n *dom.Node) {
		if !n.IsElement() {
			sb.WriteString(n.Text())
			return
		}
		switch n.Tag() {
		case "script", "style", "head", "template":
			return
		}
		inline := true
		if v, ok := w.doc.Page().ResolvedValue(w.doc.PageID(n.ID()), "", "display"); ok {
			if v == "none" {
				return
			}
			inline = v == "inline" || v == "contents"
		}
		// The resolved display can be the initial "inline" for elements whose user-agent
		// style is block-level, and positioned boxes are blockified (CSS Display 3, 2.7).
		if inline && v2(w, n, "display") != "contents" {
			if blockTags[n.Tag()] {
				inline = false
			} else if p, _ := w.doc.Page().ResolvedValue(w.doc.PageID(n.ID()), "", "position"); p == "absolute" || p == "fixed" {
				inline = false
			}
		}
		if !inline {
			sb.WriteByte(' ')
		}
		for _, c := range n.Children() {
			walk(c)
		}
		if !inline {
			sb.WriteByte(' ')
		}
	}
	walk(root)
	return collapse(sb.String())
}

// blockTags are the elements whose user-agent display is not inline (HTML, rendering section),
// used when the page has no resolved display for the element.
var blockTags = map[string]bool{"div": true, "p": true, "section": true, "article": true, "header": true,
	"footer": true, "nav": true, "main": true, "aside": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "ul": true, "ol": true, "li": true, "pre": true, "table": true, "tr": true,
	"form": true, "fieldset": true, "button": true, "dialog": true, "body": true, "br": true}

func v2(w *Window, n *dom.Node, prop string) string {
	v, _ := w.doc.Page().ResolvedValue(w.doc.PageID(n.ID()), "", prop)
	return v
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }

func (w *Window) isVisible(r changeset.Rect, ok bool) bool {
	if !ok || r.W <= 0 || r.H <= 0 {
		return false
	}
	vw, vh := w.doc.Page().Viewport()
	return r.X < vw && r.Y < vh && r.X+r.W > 0 && r.Y+r.H > 0
}

func (w *Window) hitCentre(r changeset.Rect) (x, y float64) {
	vw, vh := w.doc.Page().Viewport()
	x = math.Min(math.Max(r.X+r.W/2, 0), vw-1)
	y = math.Min(math.Max(r.Y+r.H/2, 0), vh-1)
	return
}

// elementAt is the node under the point.
func (w *Window) elementAt(x, y float64) changeset.NodeID {
	return w.doc.NodeOf(w.doc.Page().ElementFromPoint(x, y))
}

func (w *Window) hittable(n *dom.Node, r changeset.Rect) bool {
	x, y := w.hitCentre(r)
	top := w.elementAt(x, y)
	return top != 0 && (top == n.ID() || n.Contains(w.doc.Ref().Node(top)))
}

func (w *Window) describe(n *dom.Node) map[string]any {
	p := w.doc.Page()
	pid := w.doc.PageID(n.ID())
	r, ok := w.doc.BoundingClientRect(n.ID())
	vis := w.isVisible(r, ok)
	attrs := n.Attributes()
	if attrs == nil {
		attrs = map[string]string{}
	}
	// The inline style is held as properties, not as an attribute; report it as the
	// style attribute's text, properties in name order (CSSOM: cssText).
	if st := n.Style(); len(st) > 0 {
		names := make([]string, 0, len(st))
		for k := range st {
			names = append(names, k)
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, k := range names {
			parts[i] = k + ": " + st[k]
		}
		attrs = maps.Clone(attrs)
		css := strings.Join(parts, "; ") + ";"
		if old := strings.TrimSpace(attrs["style"]); old != "" {
			css = strings.TrimSuffix(old, ";") + "; " + css
		}
		attrs["style"] = css
	}
	classes := n.Classes()
	if classes == nil {
		classes = []string{}
	}
	text := collapse(n.TextContent())
	m := map[string]any{"tag": n.Tag(), "id": attrs["id"], "classes": classes, "attributes": attrs, "visible": vis}
	if st, isCtl := p.State(pid); isCtl {
		if n.Tag() == "input" || n.Tag() == "textarea" {
			if t := strings.ToLower(attrs["type"]); n.Tag() == "textarea" || (t != "checkbox" && t != "radio" && t != "button" && t != "submit" && t != "reset") {
				text = st.Value
			}
		}
		if n.Tag() == "input" || n.Tag() == "textarea" || n.Tag() == "select" {
			m["value"] = st.Value
		}
		if n.Tag() == "select" {
			m["selectedIndex"] = st.SelectedIndex
		}
		if t := strings.ToLower(attrs["type"]); n.Tag() == "input" && (t == "checkbox" || t == "radio") {
			m["checked"] = st.Checked
		}
	}
	if isEditable(n) {
		text = collapse(pageText(p.Tree(), pid))
	}
	m["text"] = text
	if ok {
		m["bounds"] = rectJSON(r)
	} else {
		m["bounds"] = nil
	}
	m["hittable"] = vis && w.hittable(n, r)
	m["focused"] = pid != onerender.NoNode && p.Focused() == pid
	m["hovered"] = pid != onerender.NoNode && p.Hovered(pid)
	m["active"] = pid != onerender.NoNode && p.Active(pid)
	m["disabled"] = pid != onerender.NoNode && p.Disabled(pid)
	return m
}

func describeFocus(w *Window) string {
	id := w.doc.ActiveElement()
	if id == 0 {
		return ""
	}
	n := w.doc.Ref().Node(id)
	if n == nil {
		return ""
	}
	s := n.Tag()
	if v := n.Attributes()["id"]; v != "" {
		s += "#" + v
	}
	for _, c := range n.Classes() {
		s += "." + c
	}
	return s
}

// focused describes the focused element as query does, or nil.
func (w *Window) focused() any {
	if id := w.doc.ActiveElement(); id != 0 {
		if n := w.doc.Ref().Node(id); n != nil && n.Tag() != "body" {
			return w.describe(n)
		}
	}
	return nil
}

const overlayRoles = "[role=dialog],[role=alertdialog],[role=menu],[role=listbox],[role=tooltip],dialog"

func (w *Window) openRoles() map[string]int {
	out := map[string]int{}
	ns, _ := w.doc.Ref().QueryAll(overlayRoles)
	for _, n := range ns {
		if r, ok := w.doc.BoundingClientRect(n.ID()); ok && w.isVisible(r, ok) {
			role := n.Attributes()["role"]
			if role == "" {
				role = "dialog"
			}
			out[role]++
		}
	}
	return out
}

type inputState struct {
	focus   string
	roles   map[string]int
	windows int
}

func (a *App) openCount() int {
	n := 0
	for _, w := range a.windows {
		if !w.closed {
			n++
		}
	}
	return n
}

func (w *Window) before() inputState {
	return inputState{focus: describeFocus(w), roles: w.openRoles(), windows: w.app.openCount()}
}

func diffRoles(a, b map[string]int) []string {
	var out []string
	for r, n := range b {
		if n > a[r] {
			out = append(out, r)
		}
	}
	sortStrings(out)
	return out
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// effect describes what input did, compared with the state before it.
func (w *Window) effect(b inputState, el *dom.Node, closed bool) map[string]any {
	e := map[string]any{}
	if closed || w.closed {
		e["windowClosed"] = true
		return e
	}
	if f := describeFocus(w); f != b.focus {
		e["focusMoved"] = true
		e["focus"] = f
	}
	after := w.openRoles()
	if o := diffRoles(b.roles, after); len(o) > 0 {
		e["opened"] = o
	}
	if c := diffRoles(after, b.roles); len(c) > 0 {
		e["closed"] = c
	}
	if n := w.app.openCount() - b.windows; n > 0 {
		e["windowsOpened"] = n
	}
	if el != nil {
		if w.doc.Ref().Node(el.ID()) == nil {
			e["elementRemoved"] = true
		} else {
			r, ok := w.doc.BoundingClientRect(el.ID())
			now := map[string]any{"text": collapse(el.TextContent()), "visible": w.isVisible(r, ok), "hittable": w.isVisible(r, ok) && w.hittable(el, r)}
			if ok && w.isVisible(r, ok) {
				x, y := w.hitCentre(r)
				if top := w.elementAt(x, y); top != 0 && top != el.ID() && !el.Contains(w.doc.Ref().Node(top)) {
					now["coveredBy"] = describeShort(w.doc.Ref().Node(top))
				}
			}
			e["elementNow"] = now
		}
	}
	return e
}

func describeShort(n *dom.Node) string {
	if n == nil {
		return ""
	}
	s := n.Tag()
	if v := n.Attributes()["id"]; v != "" {
		s += "#" + v
	}
	return s
}

// target resolves the click-style arguments (selector+index, or x+y) to a
// point in the window's content, scrolling the element into view first.
func (c *call) target() (x, y float64, el *dom.Node, err error) {
	w := c.win
	if c.has("selector") {
		sel, e := c.str("selector", "")
		if e != nil {
			return 0, 0, nil, e
		}
		idx, e := c.intv("index", 0)
		if e != nil {
			return 0, 0, nil, e
		}
		n, e := w.find(sel, idx)
		if e != nil {
			return 0, 0, nil, e
		}
		if _, ok := w.doc.BoundingClientRect(n.ID()); !ok {
			return 0, 0, nil, vErr(codeNotVisible, "%s has no box (it is hidden or not displayed)", sel)
		}
		w.doc.Page().ScrollIntoView(w.doc.PageID(n.ID()))
		w.doc.MarkDirty()
		w.doc.Page().Layout()
		r, ok := w.doc.BoundingClientRect(n.ID())
		if !ok || r.W <= 0 || r.H <= 0 {
			return 0, 0, nil, vErr(codeNotVisible, "%s has an empty box", sel)
		}
		x, y = w.hitCentre(r)
		if !w.hittable(n, r) {
			top := w.elementAt(x, y)
			return 0, 0, nil, vErr(codeObscured, "%s is covered at its centre (%.0f, %.0f) by %s", sel, x, y, describeShort(w.doc.Ref().Node(top)))
		}
		return x, y, n, nil
	}
	if !c.has("x") || !c.has("y") {
		return 0, 0, nil, vErr(codeInvalid, "give a selector, or x and y")
	}
	if x, err = c.num("x", 0); err != nil {
		return
	}
	if y, err = c.num("y", 0); err != nil {
		return
	}
	if id := w.elementAt(x, y); id != 0 {
		el = w.doc.Ref().Node(id)
	}
	return
}

// pageInjector sends input given in the page's CSS pixels: the platform takes
// logical window pixels, which the zoom and text scale stretch.
type pageInjector struct {
	*oneplatform.Injector
	z float32
}

func (p pageInjector) PointerMove(w *oneplatform.Window, x, y float32) {
	p.Injector.PointerMove(w, x*p.z, y*p.z)
}

func (p pageInjector) TouchDown(w *oneplatform.Window, id int, x, y float32) {
	p.Injector.TouchDown(w, id, x*p.z, y*p.z)
}

func (p pageInjector) TouchMove(w *oneplatform.Window, id int, x, y float32) {
	p.Injector.TouchMove(w, id, x*p.z, y*p.z)
}

func (p pageInjector) TouchUp(w *oneplatform.Window, id int, x, y float32) {
	p.Injector.TouchUp(w, id, x*p.z, y*p.z)
}

func (p pageInjector) TouchWith(w *oneplatform.Window, ph event.TouchPhase, id int, x, y, pressure float32, kind event.PointerKind) {
	p.Injector.TouchWith(w, ph, id, x*p.z, y*p.z, pressure, kind)
}

func (w *Window) injector() pageInjector {
	return pageInjector{w.app.plat.Injector(), float32(w.pageScale())}
}

func buttonOf(s string) (event.Button, error) {
	switch s {
	case "", "left":
		return event.ButtonLeft, nil
	case "middle":
		return event.ButtonMiddle, nil
	case "right":
		return event.ButtonRight, nil
	}
	return 0, vErr(codeInvalid, "button must be left, middle or right")
}

func clickVerb(name string, count int, move bool) *verb {
	return &verb{name: name, windowed: true, doc: map[string]string{
		"click": "Moves the pointer to an element's centre (or x, y), presses and releases.", "double_click": "Double-clicks an element or point.",
		"hover": "Moves the pointer to an element or point; :hover styles start.", "tap": "A finger tap at an element or point."}[name],
		args: []argSpec{{"selector", kString, "CSS selector"}, {"index", kInt, "the nth match (default 0)"}, {"x", kNum, "CSS px"}, {"y", kNum, "CSS px"}, {"button", kString, "left, middle or right"}},
		run: func(c *call) (any, error) {
			w := c.win
			btn, err := buttonOf(mustStr(c, "button"))
			if err != nil {
				return nil, err
			}
			x, y, el, err := c.target()
			if err != nil {
				return nil, err
			}
			var elJSON any
			if el != nil {
				elJSON = w.describe(el)
			}
			b := w.before()
			j := w.injector()
			j.PointerMove(w.plat, float32(x), float32(y))
			w.app.settle()
			closedBefore := w.closed
			switch {
			case name == "tap":
				j.TouchDown(w.plat, 1, float32(x), float32(y))
				j.TouchUp(w.plat, 1, float32(x), float32(y))
			case !move:
				for i := 0; i < count; i++ {
					j.PointerButton(w.plat, btn, true)
					j.PointerButton(w.plat, btn, false)
				}
			}
			w.app.settle()
			effect := w.effect(b, el, w.closed && !closedBefore)
			if name == "hover" && !w.closed {
				effect["cursor"], effect["cursorHidden"] = w.cursorKeyword(), w.plat.CursorHidden()
			}
			res := map[string]any{"at": map[string]float64{"x": x, "y": y}, "effect": effect}
			if elJSON != nil {
				res["element"] = elJSON
			}
			return res, nil
		}}
}

func mustStr(c *call, n string) string { s, _ := c.str(n, ""); return s }

func parseKeys(chord string) (mods []keys.Key, key keys.Key, err error) {
	parts := strings.Split(chord, "+")
	if chord == "+" || strings.HasSuffix(chord, "++") {
		parts = append(strings.Split(strings.TrimSuffix(chord, "+"), "+"), "+")
	}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i < len(parts)-1 {
			switch strings.ToLower(p) {
			case "ctrl", "control":
				mods = append(mods, keys.KeyLeftControl)
			case "shift":
				mods = append(mods, keys.KeyLeftShift)
			case "alt":
				mods = append(mods, keys.KeyLeftAlt)
			case "meta", "super", "cmd":
				mods = append(mods, keys.KeyLeftMeta)
			default:
				return nil, 0, vErr(codeInvalid, "unknown modifier %q in %q", p, chord)
			}
			continue
		}
		k, ok := keyByName(p)
		if !ok {
			return nil, 0, vErr(codeInvalid, "unknown key %q in %q", p, chord)
		}
		key = k
	}
	return
}

var keyAliases = map[string]string{"esc": "Escape", "return": "Enter", "del": "Delete", "up": "ArrowUp", "down": "ArrowDown",
	"left": "ArrowLeft", "right": "ArrowRight", "pgup": "PageUp", "pgdn": "PageDown", "space": "Space", " ": "Space"}

func keyByName(n string) (keys.Key, bool) {
	if a, ok := keyAliases[strings.ToLower(n)]; ok {
		n = a
	}
	if k, ok := keys.ParseKey(n); ok {
		return k, true
	}
	for k := range keys.All() {
		if strings.EqualFold(k.String(), n) {
			return k, true
		}
	}
	if len(n) == 1 {
		u := strings.ToUpper(n)
		if k, ok := keys.ParseKey("Key" + u); ok && u[0] >= 'A' && u[0] <= 'Z' {
			return k, true
		}
		if k, ok := keys.ParseKey("Digit" + n); ok {
			return k, true
		}
	}
	return 0, false
}

func (w *Window) pressChord(chord string, repeat int) error {
	mods, key, err := parseKeys(chord)
	if err != nil {
		return err
	}
	j := w.injector()
	for i := 0; i < repeat; i++ {
		for _, m := range mods {
			j.Key(w.plat, m, true)
		}
		j.Key(w.plat, key, true)
		j.Key(w.plat, key, false)
		for k := len(mods) - 1; k >= 0; k-- {
			j.Key(w.plat, mods[k], false)
		}
		w.app.settle()
	}
	return nil
}

func isTextFocus(w *Window) bool {
	id := w.doc.ActiveElement()
	if id == 0 {
		return false
	}
	n := w.doc.Ref().Node(id)
	return isField(n) || isEditable(n)
}

func pngBytes(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (w *Window) rasterImage() (*image.NRGBA, error) {
	fr, err := w.doc.Paint()
	if err != nil {
		return nil, err
	}
	vw, vh := w.doc.Page().Viewport()
	sc := w.doc.Page().DevicePixelRatio()
	ro := raster.Options{DevicePixelRatio: sc, Images: w.images()}
	pw, ph := ro.Size(vw, vh)
	img, err := raster.Render(fr.List, pw, ph, ro)
	w.doc.MarkDirty()
	return img, err
}

func allVerbs() []*verb {
	sel := argSpec{"selector", kString, "CSS selector"}
	idx := argSpec{"index", kInt, "the nth match (default 0)"}
	vs := []*verb{
		{name: "query", windowed: true, doc: "Elements matching a CSS selector: {count, matches[]}.", args: []argSpec{sel, {"limit", kInt, "at most this many matches (20, up to 200)"}, {"hovered", kBool, "only elements under the pointer"}},
			run: func(c *call) (any, error) {
				s, err := c.str("selector", "")
				if err != nil || !c.has("selector") {
					return nil, vErr(codeInvalid, "query needs a selector")
				}
				lim, err := c.intv("limit", 20)
				if err != nil {
					return nil, err
				}
				if lim < 1 || lim > 200 {
					return nil, vErr(codeInvalid, "limit must be 1 to 200")
				}
				ns, err := c.win.selectAll(s)
				if err != nil {
					return nil, err
				}
				if hovered, err := c.boolean("hovered", false); err != nil {
					return nil, err
				} else if hovered {
					doc := c.win.doc
					ns = slices.DeleteFunc(slices.Clone(ns), func(n *dom.Node) bool { return !doc.Page().Hovered(doc.PageID(n.ID())) })
				}
				out := []any{}
				for i, n := range ns {
					if i >= lim {
						break
					}
					out = append(out, c.win.describe(n))
				}
				return map[string]any{"count": len(ns), "matches": out}, nil
			}},
		{name: "page_text", windowed: true, doc: "The text of the body, or of the first match of a selector.", args: []argSpec{sel},
			run: func(c *call) (any, error) {
				if c.has("selector") {
					s, _ := c.str("selector", "")
					n, err := c.win.find(s, 0)
					if err != nil {
						return nil, err
					}
					return map[string]any{"text": c.win.visibleText(n)}, nil
				}
				if b, _ := c.win.doc.Ref().Query("body"); b != nil {
					return map[string]any{"text": c.win.visibleText(b)}, nil
				}
				return map[string]any{"text": c.win.visibleText(c.win.doc.Ref().Root())}, nil
			}},
		{name: "windows", doc: "The app's windows.", run: func(c *call) (any, error) {
			out := []any{}
			for _, w := range c.app.windows {
				pw, ph := w.plat.PixelSize()
				m := map[string]any{"id": atoiSafe(w.id), "title": w.title, "width": pw, "height": ph, "scale": w.plat.Scale(),
					"focused": w.plat.Focused(), "minimized": w.plat.Minimized(), "maximized": w.plat.Maximized(),
					"fullscreen": w.plat.Fullscreen(), "closed": w.closed, "keepAbove": w.KeepAbove(), "role": string(w.role), "zoom": w.Zoom()}
				if w.parent != nil {
					m["parent"] = atoiSafe(w.parent.id)
				}
				out = append(out, m)
			}
			return map[string]any{"backend": c.app.harnessBackend(), "windows": out}, nil
		}},
		{name: "status", windowed: true, doc: "The app's state: backend, presenter, frames, accessibility, viewport.", run: func(c *call) (any, error) {
			if !c.win.drawn && !c.win.hidden {
				// Asked before the loop's first turn: draw first, so the answer
				// describes a window that is up.
				c.app.settle()
			}
			return c.app.status(c.win), nil
		}},
		clickVerb("click", 1, false), clickVerb("double_click", 2, false), clickVerb("hover", 1, true), clickVerb("tap", 1, false),
		{name: "press", windowed: true, doc: "Presses a key or chord (Tab, Enter, Ctrl+A, Shift+Tab).", args: []argSpec{{"keys", kString, "the key or chord"}, {"repeat", kInt, "times (1)"}},
			run: func(c *call) (any, error) {
				k, err := c.str("keys", "")
				if err != nil || k == "" {
					return nil, vErr(codeInvalid, "press needs keys")
				}
				n, err := c.intv("repeat", 1)
				if err != nil || n < 1 || n > 1000 {
					return nil, vErr(codeInvalid, "repeat must be 1 to 1000")
				}
				if err := c.win.pressChord(k, n); err != nil {
					return nil, err
				}
				return map[string]any{"focused": c.win.focused()}, nil
			}},
		{name: "type", windowed: true, doc: "Types text into the focused element; with a selector it is clicked first.", args: []argSpec{{"text", kString, "the text"}, sel, idx, {"clear", kBool, "press Ctrl+A first"}},
			run: func(c *call) (any, error) {
				w := c.win
				t, err := c.str("text", "")
				if err != nil || !c.has("text") {
					return nil, vErr(codeInvalid, "type needs text")
				}
				if c.has("selector") {
					x, y, _, err := c.target()
					if err != nil {
						return nil, err
					}
					w.injector().PointerMove(w.plat, float32(x), float32(y))
					w.injector().PointerButton(w.plat, event.ButtonLeft, true)
					w.injector().PointerButton(w.plat, event.ButtonLeft, false)
					w.app.settle()
				}
				if !isTextFocus(w) && !w.findFocused() && !w.dateFocused() {
					return nil, vErr(codeNoFocus, "nothing that takes text has focus; click it first or pass a selector")
				}
				if clear, _ := c.boolean("clear", false); clear {
					if err := w.pressChord("Ctrl+A", 1); err != nil {
						return nil, err
					}
				}
				w.injector().Text(w.plat, t)
				w.app.settle()
				return map[string]any{"typed": t, "focused": w.focused()}, nil
			}},
		{name: "focus", windowed: true, doc: "Script focus (element.focus()).", args: []argSpec{sel, idx}, run: func(c *call) (any, error) {
			s, _ := c.str("selector", "")
			i, err := c.intv("index", 0)
			if err != nil {
				return nil, err
			}
			n, err := c.win.find(s, i)
			if err != nil {
				return nil, err
			}
			b := c.win.before()
			c.win.doc.Page().Focus(c.win.doc.PageID(n.ID()), onerender.FocusOptions{})
			c.win.doc.MarkDirty()
			c.app.settle()
			return map[string]any{"element": c.win.describe(n), "effect": c.win.effect(b, n, false)}, nil
		}},
		{name: "wheel", windowed: true, doc: "Turns the wheel at an element or point (notches; positive dy scrolls down).", args: []argSpec{sel, idx, {"x", kNum, ""}, {"y", kNum, ""}, {"dx", kNum, "notches"}, {"dy", kNum, "notches"}, {"modifiers", kString, "Shift, Ctrl+Shift..."}},
			run: func(c *call) (any, error) {
				dx, _ := c.num("dx", 0)
				dy, _ := c.num("dy", 0)
				x, y, el, err := c.target()
				if err != nil {
					return nil, err
				}
				b := c.win.before()
				c.win.injector().PointerMove(c.win.plat, float32(x), float32(y))
				c.app.settle()
				mods, err := c.str("modifiers", "")
				if err != nil {
					return nil, err
				}
				release, err := c.win.holdModifiers(mods)
				if err != nil {
					return nil, err
				}
				c.win.injector().Wheel(c.win.plat, float32(dx), float32(-dy))
				c.app.settle()
				release()
				return map[string]any{"at": map[string]float64{"x": x, "y": y}, "effect": c.win.effect(b, el, false)}, nil
			}},
		{name: "swipe", windowed: true, doc: "One finger drags and lifts; the box under it scrolls.", args: []argSpec{sel, idx, {"x", kNum, ""}, {"y", kNum, ""}, {"dx", kNum, "CSS px"}, {"dy", kNum, "CSS px"}, {"durationMs", kInt, "default 300"}},
			async: true, run: func(c *call) (any, error) { return c.app.swipe(c) }},
		{name: "wait", windowed: true, async: true, doc: "Runs the app until a condition holds.", args: []argSpec{sel, idx, {"until", kString, "present, absent, visible, hidden, focused, enabled, disabled"},
			{"text", kString, "exact text"}, {"textContains", kString, "substring"}, {"ms", kInt, "just let the app run"}, {"timeoutMs", kInt, "default 5000"}},
			run: func(c *call) (any, error) { return c.app.waitVerb(c) }},
		{name: "resize", windowed: true, async: true, doc: "Resizes the window to physical pixels.", args: []argSpec{{"width", kInt, ""}, {"height", kInt, ""}, {"id", kAny, "window id"}},
			run: func(c *call) (any, error) { return c.app.resizeVerb(c) }},
		{name: "close_window", doc: "Closes a window as its close button does.", args: []argSpec{{"id", kAny, "window id (default main)"}}, run: func(c *call) (any, error) {
			sel := ""
			if c.has("id") {
				sel = strings.Trim(string(c.args["id"]), `"`)
			}
			w, err := c.app.pickWindow(sel)
			if err != nil {
				return nil, err
			}
			w.Close()
			c.app.settle()
			return map[string]any{"closed": true}, nil
		}},
		{name: "keep_above", windowed: true, async: true, doc: "Reads or sets whether the window stays above others.", args: []argSpec{{"value", kBool, "set"}},
			run: func(c *call) (any, error) { return c.app.keepAboveVerb(c) }},
		{name: "gpu_simulate_loss", windowed: true, async: true, doc: "Marks the window's GPU device lost; the window moves to the CPU presenter and keeps drawing.", run: func(c *call) (any, error) {
			return c.app.gpuSimulateLoss(c)
		}},
		{name: "update", doc: "The in-app updater: {available, state, currentVersion, kind, managedBy, manifestUrl, hasPublicKey, progress, offer, error}.", args: []argSpec{{"action", kString, "check, download or apply: starts that step; poll the verb"}},
			run: func(c *call) (any, error) {
				action, err := c.str("action", "")
				if err != nil {
					return nil, err
				}
				var u updhook.Hook
				ok := updhook.Of != nil
				if ok {
					u, ok = updhook.Of(c.app.cfg.Updater)
				}
				if !ok {
					if action != "" {
						return nil, errors.New("this build has no update address")
					}
					return map[string]any{"available": false}, nil
				}
				if action != "" {
					if err := u.Begin(action); err != nil {
						return nil, err
					}
				}
				return u.Report(), nil
			}},
		{name: "quit", doc: "Asks the app to quit; the reply is sent first.", run: func(c *call) (any, error) {
			return afterResult{v: map[string]any{"quitting": true}, after: func() { c.app.Quit() }}, nil
		}},
		{name: "capture", windowed: true, doc: "A PNG of the window or an element.", args: []argSpec{{"source", kString, "auto, window, gpu or raster"}, sel, idx, {"path", kString, "write the PNG here"}, {"inline", kBool, "return the image"}},
			run: func(c *call) (any, error) { return c.app.captureVerb(c) }},
		{name: "menu_bar", doc: "The menu bar and the tray menu.", args: []argSpec{{"path", kString, ""}, {"global_menu", kString, "headless: up or down"}}, run: func(c *call) (any, error) {
			return c.app.menuBarVerb(c)
		}},
		nativeDialogVerb(),
		notificationsVerb(),
		{name: "press_hotkey", doc: "macOS and Windows: sends a bound hotkey's event.", args: []argSpec{{"id", kString, "the hotkey id"}}, run: func(c *call) (any, error) {
			return c.app.pressHotkeyVerb(c)
		}},
		{name: "reload", doc: "Hot reload state; with wait, blocks until a reload has finished.", async: true, args: []argSpec{{"wait", kBool, ""}, {"since", kInt, "generation already seen"}, {"timeoutMs", kInt, "default 60000"}}, run: func(c *call) (any, error) {
			return c.app.reloadVerb(c)
		}},
	}
	vs = append(vs, inspectionVerbs()...)
	vs = append(vs, transferVerbs()...)
	vs = append(vs, gestureVerbs()...)
	vs = append(vs, printVerbs()...)
	vs = append(vs, displayVerbs()...)
	vs = append(vs, eventVerbs()...)
	vs = append(vs, integrationVerbs()...)
	return append(vs, textVerbs()...)
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n = n*10 + int(r-'0')
		}
	}
	return n
}

// viewportJSON keeps the order the harness's clients read.
type viewportJSON struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Scale  float64 `json:"scale"`
}

func (a *App) status(w *Window) map[string]any {
	vw, vh := w.doc.Page().Viewport()
	st := a.accessibilityState()
	acc := map[string]any{"state": st.state}
	if st.reason != "" {
		acc["reason"] = st.reason
	}
	if st.detail != "" {
		acc["detail"] = st.detail
	}
	presented := w.frames
	if a.cfg.Headless {
		presented = 0 // drawn, but there is no screen to put a frame on
	}
	m := map[string]any{"pid": os.Getpid(), "backend": a.harnessBackend(), "gpu": false, "presenter": w.Presenter().String(),
		"presentedFrames": presented, "pageCreations": w.pageCreations, "accessibility": acc, "animating": w.doc.Page().Animating() || w.doc.Page().ImagesAnimating(),
		"viewport": viewportJSON{vw, vh, w.plat.Scale()}, "focused": w.plat.Focused()}
	if !a.cfg.Headless && w.pres != nil {
		ps := present.StatusOf(w.pres)
		m["gpu"] = ps.Kind == present.GPU
		if ps.Reason != present.ReasonNone {
			m["presenterReason"] = string(ps.Reason)
		}
		if ps.Detail != "" {
			m["presenterDetail"] = ps.Detail
		}
	}
	return m
}

func (a *App) swipe(c *call) (any, error) {
	dx, _ := c.num("dx", 0)
	dy, _ := c.num("dy", 0)
	dur, _ := c.intv("durationMs", 300)
	var x, y float64
	var el *dom.Node
	var w *Window
	var b inputState
	var terr error
	if err := a.Do(context.Background(), func() {
		w = c.win
		x, y, el, terr = c.target()
		if terr == nil {
			b = w.before()
		}
	}); err != nil {
		return nil, err
	}
	if terr != nil {
		return nil, terr
	}
	const steps = 10
	_ = a.Do(context.Background(), func() { w.injector().TouchDown(w.plat, 1, float32(x), float32(y)); a.settle() })
	for i := 1; i <= steps; i++ {
		f := float64(i) / float64(steps)
		time.Sleep(time.Duration(dur/steps) * time.Millisecond)
		_ = a.Do(context.Background(), func() {
			w.injector().TouchMove(w.plat, 1, float32(x+dx*f), float32(y+dy*f))
			a.settle()
		})
	}
	var res map[string]any
	_ = a.Do(context.Background(), func() {
		w.injector().TouchUp(w.plat, 1, float32(x+dx), float32(y+dy))
		a.settle()
		res = map[string]any{"at": map[string]float64{"x": x, "y": y}, "effect": w.effect(b, el, false)}
		if el != nil {
			res["element"] = w.describe(el)
		}
	})
	return res, nil
}

func (a *App) waitVerb(c *call) (any, error) {
	timeout, err := c.intv("timeoutMs", 5000)
	if err != nil {
		return nil, err
	}
	if c.has("ms") {
		ms, err := c.intv("ms", 0)
		if err != nil || ms < 0 {
			return nil, vErr(codeInvalid, "ms must be zero or more")
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		_ = a.Do(context.Background(), a.settle)
		return map[string]any{"result": "waited", "ms": ms}, nil
	}
	selector, _ := c.str("selector", "")
	until, _ := c.str("until", "")
	if until == "" {
		until = "present"
	}
	switch until {
	case "present", "absent", "visible", "hidden", "focused", "enabled", "disabled":
	default:
		return nil, vErr(codeInvalid, "until must be present, absent, visible, hidden, focused, enabled or disabled")
	}
	text, hasText := "", c.has("text")
	text, _ = c.str("text", "")
	contains, hasContains := "", c.has("textContains")
	contains, _ = c.str("textContains", "")
	idx, _ := c.intv("index", 0)
	w := c.win
	if selector != "" {
		var bad error
		_ = a.Do(context.Background(), func() { _, bad = w.selectAll(selector) })
		if bad != nil {
			return nil, bad
		}
	}
	v, ok := a.poll(context.Background(), time.Duration(timeout)*time.Millisecond, func() (bool, any) {
		var n *dom.Node
		if selector != "" {
			ns, _ := w.selectAll(selector)
			if idx < len(ns) {
				n = ns[idx]
			}
		}
		state := "no match"
		if n != nil {
			state = "matched"
		}
		if selector != "" {
			switch until {
			case "absent":
				if n != nil {
					return false, state
				}
			case "present":
				if n == nil {
					return false, state
				}
			default:
				if n == nil {
					return false, state
				}
				r, okb := w.doc.BoundingClientRect(n.ID())
				pid := w.doc.PageID(n.ID())
				switch until {
				case "visible":
					if !w.isVisible(r, okb) {
						return false, "not visible"
					}
				case "hidden":
					if w.isVisible(r, okb) {
						return false, "visible"
					}
				case "focused":
					if w.doc.Page().Focused() != pid {
						return false, "not focused"
					}
				case "enabled":
					if w.doc.Page().Disabled(pid) {
						return false, "disabled"
					}
				case "disabled":
					if !w.doc.Page().Disabled(pid) {
						return false, "enabled"
					}
				}
			}
		}
		if hasText || hasContains {
			var got string
			if n != nil {
				got = w.describe(n)["text"].(string)
			} else if selector == "" {
				if b, _ := w.doc.Ref().Query("body"); b != nil {
					got = collapse(b.TextContent())
				}
			} else {
				return false, state
			}
			if hasText && got != text {
				return false, "text is " + got
			}
			if hasContains && !strings.Contains(got, contains) {
				return false, "text is " + got
			}
		}
		return true, "matched"
	})
	if !ok {
		return nil, vErr(codeTimeout, "gave up after %d ms waiting for %q (%v); last seen: %v", timeout, selector, until, v)
	}
	return map[string]any{"result": "matched"}, nil
}

func (a *App) resizeVerb(c *call) (any, error) {
	wd, err := c.intv("width", 0)
	if err != nil || wd < 1 {
		return nil, vErr(codeInvalid, "resize needs a width in pixels")
	}
	ht, err := c.intv("height", 0)
	if err != nil || ht < 1 {
		return nil, vErr(codeInvalid, "resize needs a height in pixels")
	}
	if wd > 16384 || ht > 16384 {
		return nil, vErr(codeInvalid, "the size is out of range")
	}
	w := c.win
	if c.has("id") {
		sel := strings.Trim(string(c.args["id"]), `"`)
		var e error
		_ = a.Do(context.Background(), func() { w, e = a.pickWindow(sel) })
		if e != nil {
			return nil, e
		}
	}
	_ = a.Do(context.Background(), func() {
		sc := w.plat.Scale()
		w.plat.Resize(int(math.Round(float64(wd)/sc)), int(math.Round(float64(ht)/sc)))
	})
	_, ok := a.poll(context.Background(), 8*time.Second, func() (bool, any) {
		a.settle()
		pw, ph := w.plat.PixelSize()
		return pw == wd && ph == ht && !w.needsFrame(), nil
	})
	if !ok {
		return nil, vErr(codeTimeout, "the window did not reach %d x %d", wd, ht)
	}
	return map[string]any{"width": wd, "height": ht}, nil
}

func (a *App) keepAboveVerb(c *call) (any, error) {
	w := c.win
	if c.has("value") {
		v, err := c.boolean("value", false)
		if err != nil {
			return nil, err
		}
		var serr error
		_ = a.Do(context.Background(), func() { serr = w.SetKeepAbove(v) })
		if serr != nil && !w.plat.CanKeepAbove() {
			return nil, vErr(codeUnavailable, "%v", serr)
		}
	}
	v, ok := a.poll(context.Background(), 2*time.Second, func() (bool, any) {
		a.settle()
		return !c.has("value") || w.plat.KeepAbove() == w.keepAbove || !w.plat.CanKeepAbove(), nil
	})
	_ = v
	_ = ok
	var res map[string]any
	_ = a.Do(context.Background(), func() {
		res = map[string]any{"keepAbove": w.plat.KeepAbove(), "canKeepAbove": w.plat.CanKeepAbove(), "pending": false}
	})
	return res, nil
}

func (a *App) captureVerb(c *call) (any, error) {
	w := c.win
	// A frame that is due, the first one above all, is drawn before the capture.
	a.settle()
	source, _ := c.str("source", "auto")
	switch source {
	case "auto", "window", "gpu", "raster":
	default:
		return nil, vErr(codeInvalid, "source must be auto, window, gpu or raster")
	}
	path, _ := c.str("path", "")
	inline, hasInline := c.boolean("inline", path == "")
	_ = hasInline
	var img *image.NRGBA
	used := source
	switch source {
	case "gpu":
		if w.pres == nil || present.StatusOf(w.pres).Kind != present.GPU {
			return nil, vErr(codeUnavailable, "the gpu capture needs a graphics device; this window is drawn on the CPU")
		}
		if img = w.pres.Image(); img == nil {
			return nil, vErr(codeInternal, "the GPU frame could not be read back")
		}
	case "raster":
		var err error
		if img, err = w.rasterImage(); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
	default:
		img = w.lastDrawn()
		used = "window"
		if img == nil {
			var err error
			if img, err = w.rasterImage(); err != nil {
				return nil, vErr(codeInternal, "%v", err)
			}
			used = "raster"
		}
	}
	if c.has("selector") {
		s, _ := c.str("selector", "")
		i, err := c.intv("index", 0)
		if err != nil {
			return nil, err
		}
		n, err := w.find(s, i)
		if err != nil {
			return nil, err
		}
		r, ok := w.doc.BoundingClientRect(n.ID())
		if !ok || r.W <= 0 || r.H <= 0 {
			return nil, vErr(codeNotVisible, "%s has no box to capture", s)
		}
		sc := w.doc.Page().DevicePixelRatio()
		rect := image.Rect(int(math.Floor(r.X*sc)), int(math.Floor(r.Y*sc)), int(math.Ceil((r.X+r.W)*sc)), int(math.Ceil((r.Y+r.H)*sc))).Intersect(img.Rect)
		sub := image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		for y := 0; y < rect.Dy(); y++ {
			copy(sub.Pix[y*sub.Stride:(y+1)*sub.Stride], img.Pix[(rect.Min.Y+y)*img.Stride+rect.Min.X*4:(rect.Min.Y+y)*img.Stride+rect.Max.X*4])
		}
		img = sub
	}
	data, err := pngBytes(img)
	if err != nil {
		return nil, vErr(codeInternal, "%v", err)
	}
	meta := map[string]any{"source": used, "width": img.Rect.Dx(), "height": img.Rect.Dy(), "bytes": len(data)}
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
		meta["path"] = path
	}
	if inline {
		return imageResult{meta: meta, png: data}, nil
	}
	return meta, nil
}

var _ = native.ModifiersOf
var _ json.RawMessage

// gpuSimulateLoss loses the shared graphics device as a driver reset would.
// The window moves to the CPU presenter at once and redraws; other windows
// move as they next draw.
func (a *App) gpuSimulateLoss(c *call) (any, error) {
	w := c.win
	var before, after present.Status
	var serr error
	_ = a.Do(context.Background(), func() {
		if a.cfg.Headless || w.pres == nil {
			serr = present.ErrUnavailable
			return
		}
		before, after, serr = present.SimulateLoss(w.pres)
		if serr == nil {
			for _, o := range a.windows {
				o.invalid = true
			}
		}
	})
	if serr != nil {
		if a.cfg.Headless {
			return nil, vErr(codeUnavailable, "a headless window has no GPU device")
		}
		ps := present.StatusOf(w.pres)
		return nil, vErr(codeUnavailable, "this window is drawn on the %s presenter (%s), so it has no GPU device to lose", ps.Kind, ps.Reason)
	}
	a.settle()
	st := func(s present.Status) map[string]any {
		// The reason is a name even when there is none to give.
		reason := string(s.Reason)
		if reason == "" {
			reason = "None"
		}
		m := map[string]any{"presenter": string(s.Kind), "reason": reason}
		if s.Detail != "" {
			m["detail"] = s.Detail
		}
		return m
	}
	return map[string]any{"before": st(before), "after": st(after)}, nil
}
