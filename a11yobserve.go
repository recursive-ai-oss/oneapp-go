package oneapp

import (
	"recursiveai.org/go/oneui/changeset"
)

// maxObserved bounds the changes kept for the next update; past it the tree is
// built again.
const maxObserved = 1 << 14

// observe has the tree told what the document's change sets name. Text and
// structure are found by comparing the styled tree; attributes are not all
// there, and the index has to see elements come and go.
func (t *axTree) observe() {
	ref := t.doc.Ref()
	t.doc.Observe(func(changes []changeset.Change) {
		name := func(id changeset.NodeID, attribute string) {
			if el := ref.Node(id); el != nil && el.Tag() != "" {
				t.changed = append(t.changed, attrChange{el, attribute})
			}
		}
		// A window that shows no frames takes its changes all at once later.
		if t.stale = t.stale || len(t.changed)+len(changes) > maxObserved; t.stale {
			t.changed = nil
			return
		}
		for _, c := range changes {
			switch c.Kind {
			case changeset.SetAttribute, changeset.RemoveAttribute:
				name(c.Node, c.Name)
			case changeset.AddClass, changeset.RemoveClass:
				name(c.Node, "class")
			case changeset.SetStyle, changeset.RemoveStyle:
				name(c.Node, "style")
			case changeset.SetProperty:
				name(c.Node, c.Name)
			case changeset.SetText:
				if el := ref.Node(c.Node); el != nil {
					if el.Tag() == "" {
						el = el.Parent()
					}
					if el != nil {
						t.changed = append(t.changed, attrChange{el, "children"})
					}
				}
			case changeset.Insert, changeset.Move:
				t.removed = t.removed || c.Kind == changeset.Move
				name(c.Node, "children")
				if el := ref.Node(c.Other); el != nil && el.Tag() != "" {
					t.changed = append(t.changed, attrChange{el: el})
				}
			case changeset.Remove:
				t.removed = true
			case changeset.ShowModal, changeset.ShowDialog, changeset.CloseDialog, changeset.ShowPopover,
				changeset.HidePopover, changeset.TogglePopover:
				name(c.Node, "open")
			}
		}
	})
}
