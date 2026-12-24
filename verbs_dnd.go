package oneapp

import (
	"slices"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/event"
)

// osDropVerb plays a drag from another program over a headless window.
func osDropVerb() *verb {
	sel := argSpec{"selector", kString, "CSS selector"}
	return &verb{name: "os_drop", windowed: true, doc: "A drag of files or text from another program over an element, dropped there by default (headless windows).",
		args: []argSpec{sel, {"index", kInt, ""}, {"x", kNum, "CSS px"}, {"y", kNum, "CSS px"}, {"files", kArr, "absolute paths"}, {"text", kString, ""}, {"html", kString, ""}, {"urls", kArr, "links"}, {"allowed", kArr, "copy, move, link"}, {"end", kString, "drop (default), leave or hover"}},
		run:  func(c *call) (any, error) { return c.osDrop() }}
}

func (c *call) osDrop() (any, error) {
	w := c.win
	if !c.app.cfg.Headless {
		return nil, vErr(codeUnavailable, "os_drop plays a drag over headless windows only")
	}
	if !w.AcceptsDrops() {
		return nil, vErr(codeUnavailable, "the window takes no drops")
	}
	var data oneplatform.DragData
	var err error
	if data.Files, err = c.strs("files"); err != nil {
		return nil, err
	}
	if len(chosenFiles(data.Files)) != len(data.Files) {
		return nil, vErr(codeInvalid, "every file must be an existing file")
	}
	if data.URLs, err = c.strs("urls"); err != nil {
		return nil, err
	}
	if data.Text, err = c.str("text", ""); err != nil {
		return nil, err
	}
	if data.HTML, err = c.str("html", ""); err != nil {
		return nil, err
	}
	allowed := event.DragCopy | event.DragMove
	if c.has("allowed") {
		names, err := c.strs("allowed")
		if err != nil {
			return nil, err
		}
		allowed = event.DragNone
		for _, n := range names {
			allowed |= dragAction(n)
		}
	}
	end, err := c.str("end", "drop")
	if err != nil || (end != "drop" && end != "leave" && end != "hover") {
		return nil, vErr(codeInvalid, "end must be drop, leave or hover")
	}
	x, y, _, err := c.target()
	if err != nil {
		return nil, err
	}
	z := w.pageScale()
	px, py := float32(x*z), float32(y*z)
	j := w.injector()
	if !j.DragEnter(w.plat, data, allowed, px, py) {
		return nil, vErr(codeInvalid, "nothing that can be dragged: give files (absolute), text, html or urls with a scheme")
	}
	j.DragOver(w.plat, px, py)
	c.app.settle()
	res := map[string]any{"accepted": w.drag.accepted.String(), "over": map[string]float64{"x": x, "y": y}}
	switch end {
	case "drop":
		j.Drop(w.plat, px, py)
		c.app.settle()
		a, _ := j.DropResult(w.plat)
		res["result"] = a.String()
	case "leave":
		j.DragLeave(w.plat)
		c.app.settle()
	}
	return res, nil
}

// osDragOutVerb shows what a page's drag handed to the system, and ends it.
func osDragOutVerb() *verb {
	return &verb{name: "os_drag_out", windowed: true, doc: "The drag the page handed to the system; with finish it ends as a target would (headless windows).",
		args: []argSpec{{"finish", kString, "copy, move, link or none"}},
		run: func(c *call) (any, error) {
			w := c.win
			if !c.app.cfg.Headless {
				return nil, vErr(codeUnavailable, "os_drag_out works on headless windows only")
			}
			j := w.injector()
			sent, allowed, ok := j.StartedDrag(w.plat)
			res := map[string]any{"started": ok}
			if ok {
				files, urls := []string{}, []string{}
				if w.drag.data != nil {
					d, _ := dragOut(w.drag.data)
					files, urls = append(files, d.Files...), append(urls, d.URLs...)
				}
				names := []string{}
				for _, a := range []event.DragAction{event.DragCopy, event.DragMove, event.DragLink} {
					if allowed&a != 0 {
						names = append(names, a.String())
					}
				}
				res["files"], res["urls"], res["allowed"] = files, urls, names
				if b, ok := sent["text/plain;charset=utf-8"]; ok {
					res["text"] = string(b)
				}
				if b, ok := sent[mimeHTML]; ok {
					res["html"] = string(b)
				}
			}
			if c.has("finish") {
				f, err := c.str("finish", "")
				if err != nil || !slices.Contains([]string{"copy", "move", "link", "none"}, f) {
					return nil, vErr(codeInvalid, "finish must be copy, move, link or none")
				}
				if !j.CompleteDrag(w.plat, dragAction(f)) {
					return nil, vErr(codeUnavailable, "no drag is running")
				}
				c.app.settle()
			}
			return res, nil
		}}
}
