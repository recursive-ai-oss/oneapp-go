package native

import (
	"recursiveai.org/go/oneapp/canvas"
	"recursiveai.org/go/oneui/changeset"
)

// Sink is what a component context mounted in the page writes to. It is the
// Document itself unless the page was made from HTML that has nodes of its own:
// a context numbers its nodes from the same start, so its ids are then
// translated on the way in and back on the way out.
func (d *Document) Sink() changeset.Sink {
	if d.ids == changeset.FirstID {
		return d
	}
	d.mounts = &mounted{Document: d, in: map[changeset.NodeID]changeset.NodeID{}, out: map[changeset.NodeID]changeset.NodeID{}}
	return d.mounts
}

type mounted struct {
	*Document
	in, out map[changeset.NodeID]changeset.NodeID // context to document and back
	to      changeset.Dispatcher
}

// local is the document's id for a context's id. The root and "none" are the
// same on both sides.
func (m *mounted) local(id changeset.NodeID) changeset.NodeID {
	if id < changeset.FirstID {
		return id
	}
	if v, ok := m.in[id]; ok {
		return v
	}
	return ^changeset.NodeID(0) // unknown: the document refuses it
}

func (m *mounted) remote(id changeset.NodeID) changeset.NodeID {
	if v, ok := m.out[id]; ok {
		return v
	}
	if id < changeset.FirstID {
		return id
	}
	return 0 // a node of the page's own HTML
}

// CanvasNode translates a context's id for canvas.Of.
func (m *mounted) CanvasNode(id changeset.NodeID, opts ...canvas.Option) (*canvas.Context, error) {
	return m.Document.CanvasNode(m.local(id), opts...)
}

func (m *mounted) Apply(cs changeset.ChangeSet) error {
	changes := append([]changeset.Change(nil), cs.Changes...)
	for i := range changes {
		c := &changes[i]
		switch c.Kind {
		case changeset.CreateElement, changeset.CreateElementNS, changeset.CreateText:
			id := m.ids
			m.ids++
			m.in[c.Node], m.out[id] = id, c.Node
			c.Node = id
			continue
		case changeset.AddStyleSheet:
			continue
		case changeset.Insert, changeset.Move:
			c.Other, c.Before = m.local(c.Other), m.local(c.Before)
		}
		c.Node = m.local(c.Node)
	}
	cs.Changes = changes
	return m.Document.Apply(cs)
}

func (m *mounted) SetDispatcher(x changeset.Dispatcher) {
	m.to = x
	m.Document.SetDispatcher(m)
}

// Dispatch implements changeset.Dispatcher for the context behind the sink.
func (m *mounted) Dispatch(node changeset.NodeID, ev *changeset.Event) {
	n := m.remote(node)
	if n == 0 {
		return
	}
	ev.Target, ev.CurrentTarget, ev.RelatedTarget = m.remote(ev.Target), m.remote(ev.CurrentTarget), m.remote(ev.RelatedTarget)
	if l := ev.TouchLists; l != nil {
		for _, list := range [][]changeset.TouchPoint{l.Touches, l.TargetTouches, l.ChangedTouches} {
			for i := range list {
				list[i].Target = m.remote(list[i].Target)
			}
		}
	}
	m.to.Dispatch(n, ev)
}

func (m *mounted) BoundingClientRect(n changeset.NodeID) (changeset.Rect, bool) {
	return m.Document.BoundingClientRect(m.local(n))
}

func (m *mounted) ScrollMetrics(n changeset.NodeID) (changeset.ScrollMetrics, bool) {
	return m.Document.ScrollMetrics(m.local(n))
}

func (m *mounted) ElementState(n changeset.NodeID) (changeset.ElementState, bool) {
	return m.Document.ElementState(m.local(n))
}

func (m *mounted) MediaState(n changeset.NodeID) (changeset.MediaState, bool) {
	return m.Document.MediaState(m.local(n))
}

func (m *mounted) ControlMedia(n changeset.NodeID, cmd changeset.MediaCommand) bool {
	return m.Document.ControlMedia(m.local(n), cmd)
}

func (m *mounted) CanPlayType(n changeset.NodeID, mimeType string) string {
	return m.Document.CanPlayType(m.local(n), mimeType)
}

func (m *mounted) TabbableNodes(root changeset.NodeID) []changeset.NodeID {
	var out []changeset.NodeID
	for _, id := range m.Document.TabbableNodes(m.local(root)) {
		if r := m.remote(id); r != 0 {
			out = append(out, r)
		}
	}
	return out
}

func (m *mounted) ActiveElement() changeset.NodeID { return m.remote(m.Document.ActiveElement()) }

func (m *mounted) Contains(a, n changeset.NodeID) bool {
	return m.Document.Contains(m.local(a), m.local(n))
}

func (m *mounted) IsInert(n changeset.NodeID) bool { return m.Document.IsInert(m.local(n)) }

func (m *mounted) ElementProxy(node changeset.NodeID, tag string) (any, error) {
	return m.Document.ElementProxy(m.local(node), tag)
}
