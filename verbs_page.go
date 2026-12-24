package oneapp

import (
	"recursiveai.org/go/onerender"
)

// elementVerb opens and closes dialogs and popovers as the DOM's methods do.
func elementVerb() *verb {
	return &verb{name: "element", windowed: true, doc: "Opens or closes a dialog or popover: show, showModal, close, showPopover, hidePopover.",
		args: []argSpec{{"selector", kString, "CSS selector"}, {"index", kInt, "the nth match (default 0)"}, {"action", kString, "what to call"}},
		run: func(c *call) (any, error) {
			w := c.win
			sel, err := c.str("selector", "")
			if err != nil {
				return nil, err
			}
			idx, err := c.intv("index", 0)
			if err != nil {
				return nil, err
			}
			action, err := c.str("action", "")
			if err != nil {
				return nil, err
			}
			n, err := w.find(sel, idx)
			if err != nil {
				return nil, err
			}
			p, id := w.doc.Page(), w.doc.PageID(n.ID())
			// An open dialog or popover is displayed, a closed one is not.
			open := func() bool { p.Layout(); return p.CheckVisibility(id, onerender.VisibilityOptions{}) }
			before := open()
			// The wrong kind of element is an error even where it shows already.
			_, popover := n.Attributes()["popover"]
			switch action {
			case "show", "showModal", "close":
				if n.Tag() != "dialog" {
					return nil, vErr(codeInvalid, "%s is for a dialog", action)
				}
			case "showPopover", "hidePopover":
				if !popover {
					return nil, vErr(codeInvalid, "%s is for an element with the popover attribute", action)
				}
			}
			var callErr error
			_ = w.doc.Guard(func() {
				switch action {
				case "show":
					callErr = p.ShowDialog(id)
				case "showModal":
					callErr = p.ShowModal(id)
				case "close":
					if before {
						callErr = p.CloseDialog(id)
					}
				case "showPopover":
					callErr = p.ShowPopover(id)
				case "hidePopover":
					callErr = p.HidePopover(id)
				default:
					callErr = vErr(codeInvalid, "action must be show, showModal, close, showPopover or hidePopover")
				}
			})
			w.doc.MarkDirty()
			c.app.settle()
			after := open()
			// Asking for the state the element is in already changes nothing.
			if callErr != nil && !(before && after) {
				if _, ok := callErr.(*verbError); ok {
					return nil, callErr
				}
				return nil, vErr(codeInvalid, "%v", callErr)
			}
			return map[string]any{"selector": sel, "action": action, "done": before != after, "open": after}, nil
		}}
}

// effectAllowed spells a set of operations as DataTransfer.effectAllowed does.
func effectAllowed(ops []string) string {
	var c, m, l bool
	for _, o := range ops {
		c, m, l = c || o == "copy", m || o == "move", l || o == "link"
	}
	switch {
	case c && m && l:
		return "all"
	case c && m:
		return "copyMove"
	case c && l:
		return "copyLink"
	case m && l:
		return "linkMove"
	case c:
		return "copy"
	case m:
		return "move"
	case l:
		return "link"
	}
	return "none"
}
