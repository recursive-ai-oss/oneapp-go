package native

import (
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// routeBodyKeys delivers a key event that has nothing focused to the elements
// the top-level component put in the body. Such an event targets the body (UI
// Events), which no component template can name, so without this an app-wide
// shortcut handler would only hear keys from focused elements.
func (d *Document) routeBodyKeys() {
	body := d.PageID(changeset.Root)
	for _, typ := range []string{"keydown", "keyup", "keypress"} {
		d.page.AddEventListener(body, typ, func(e *onerender.Event) {
			root := d.ref.Node(changeset.Root)
			if e.Target != body || root == nil {
				return
			}
			for _, c := range root.Children() {
				if _, ok := d.listeners[c.ID()][e.Type]; ok {
					d.deliver(c.ID(), e)
				}
			}
		}, onerender.ListenerOptions{})
	}
}
