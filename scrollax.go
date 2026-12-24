package oneapp

import (
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// Scroll buttons and scroll markers are parts the style sheet generates, so
// the document holds no element for them; the accessibility trees take them
// from the page (CSS Overflow 5, scroll buttons and scroll markers).

// scrollPartBase keeps the parts' accessibility ids apart from element ids.
const scrollPartBase = 1 << 40

// scrollPart is a button, or a marker group with its markers.
type scrollPart struct {
	onerender.ScrollControl
	Markers []onerender.ScrollControl
}

// scrollParts are what an element's scrolling adds to the tree: parts listed
// before the element and after it, and the elements tab markers make tab
// panels, true for those not shown.
type scrollParts struct {
	before, after []scrollPart
	panels        map[changeset.NodeID]bool
}

func (w *Window) scrollParts(n changeset.NodeID) scrollParts {
	var out scrollParts
	pg := w.doc.Page()
	var parts []scrollPart
	group := -1
	for _, c := range pg.ScrollControls(w.doc.PageID(n)) {
		switch c.Role {
		case onerender.ScrollRoleNavigation, onerender.ScrollRoleTabList:
			group = len(parts)
			parts = append(parts, scrollPart{ScrollControl: c})
		case onerender.ScrollRoleLink, onerender.ScrollRoleTab:
			if group < 0 {
				continue
			}
			parts[group].Markers = append(parts[group].Markers, c)
			if c.ElementRole == onerender.ScrollRoleTabPanel {
				owner, _ := pg.Tree().PseudoOf(c.Node)
				if out.panels == nil {
					out.panels = map[changeset.NodeID]bool{}
				}
				out.panels[w.doc.NodeOf(owner)] = c.ElementHidden
			}
		default:
			parts = append(parts, scrollPart{ScrollControl: c})
		}
	}
	// A group listed after the buttons is placed after the element.
	if group > 0 {
		out.before, out.after = parts[:group], parts[group:]
	} else {
		out.before = parts
	}
	return out
}

// harness renders a part for the a11y verb.
func (p scrollPart) harness() map[string]any {
	one := func(c onerender.ScrollControl) map[string]any {
		m := map[string]any{"role": c.Role, "name": c.Name}
		if c.Role != onerender.ScrollRoleNavigation && c.Role != onerender.ScrollRoleTabList {
			m["focusable"] = !c.Disabled
		}
		if c.Disabled {
			m["disabled"] = true
		}
		if c.Focused {
			m["focused"] = true
		}
		if c.Role == onerender.ScrollRoleTab && c.Current {
			m["selected"] = true
		}
		return m
	}
	m := one(p.ScrollControl)
	if len(p.Markers) > 0 {
		kids := make([]map[string]any, len(p.Markers))
		for i, c := range p.Markers {
			kids[i] = one(c)
		}
		m["children"] = kids
	}
	return m
}

// addScrollPart puts a part into an accessibility snapshot and returns its id.
func (w *Window) addScrollPart(s *snapshot, parent a11y.NodeID, c onerender.ScrollControl, markers []onerender.ScrollControl) a11y.NodeID {
	id := a11y.NodeID(scrollPartBase + int64(c.Node))
	z := w.pageScale()
	out := a11y.Node{ID: id, Parent: parent, Name: c.Name,
		Bounds: a11y.Rect{X: c.Bounds.X * z, Y: c.Bounds.Y * z, Width: c.Bounds.W * z, Height: c.Bounds.H * z}}
	switch c.Role {
	case onerender.ScrollRoleNavigation:
		out.Role = a11y.RoleNavigation
	case onerender.ScrollRoleTabList:
		out.Role = a11y.RoleTabList
	case onerender.ScrollRoleLink:
		out.Role = a11y.RoleLink
	case onerender.ScrollRoleTab:
		out.Role = a11y.RoleTab
		out.States |= a11y.StateSelectable
		if c.Current {
			out.States |= a11y.StateSelected
		}
	default:
		out.Role = a11y.RoleButton
	}
	if c.Disabled {
		out.States |= a11y.StateDisabled
	} else if len(markers) == 0 && c.Role != onerender.ScrollRoleNavigation && c.Role != onerender.ScrollRoleTabList {
		out.States |= a11y.StateFocusable
		out.Actions = []a11y.Action{a11y.ActionPress}
	}
	if c.Focused {
		out.States |= a11y.StateFocused
		s.focus = id
	}
	for _, m := range markers {
		out.Children = append(out.Children, w.addScrollPart(s, id, m, nil))
	}
	s.nodes[id] = out
	return id
}
