package kit

import (
	"sync"

	"recursiveai.org/go/oneui"
)

// menuEntry is what a menu needs to know about one of its items: the text
// typeahead matches, whether it can be chosen, and what choosing it does.
// fire reports whether the menu should close afterwards.
type menuEntry interface {
	entryText() string
	entryDisabled() bool
	fire() (closeMenu bool)
}

type entryKey struct {
	ctx  *oneui.Context
	node oneui.NodeID
}

// entries maps the element of every mounted menu item to its component. A
// menu's items are built from its slot, so the menu cannot hold them itself;
// it finds them by the nodes the document reports (focus, tab order, event
// targets). One context belongs to one goroutine, but there may be several
// contexts, so the map is guarded.
var entries = struct {
	sync.Mutex
	m map[entryKey]menuEntry
}{m: map[entryKey]menuEntry{}}

// registerEntry records an item's element and returns the function that
// forgets it.
func registerEntry(ctx *oneui.Context, n oneui.NodeID, e menuEntry) (forget func()) {
	k := entryKey{ctx, n}
	entries.Lock()
	entries.m[k] = e
	entries.Unlock()
	return func() {
		entries.Lock()
		delete(entries.m, k)
		entries.Unlock()
	}
}

func entryOf(ctx *oneui.Context, n oneui.NodeID) (menuEntry, bool) {
	entries.Lock()
	defer entries.Unlock()
	e, ok := entries.m[entryKey{ctx, n}]
	return e, ok
}

// entryAt finds the item that contains an event's target.
func entryAt(ctx *oneui.Context, target oneui.NodeID) (menuEntry, bool) {
	entries.Lock()
	var cand []entryKey
	for k := range entries.m {
		if k.ctx == ctx {
			cand = append(cand, k)
		}
	}
	entries.Unlock()
	for _, k := range cand {
		if k.node == target {
			return entryOf(ctx, k.node)
		}
		if in, err := ctx.Contains(k.node, target); err == nil && in {
			return entryOf(ctx, k.node)
		}
	}
	return nil, false
}
