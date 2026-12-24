package native

import (
	"fmt"
	"slices"

	"recursiveai.org/go/oneui/changeset"
)

// MaxValueLength is the longest attribute value, text node or style value the
// page holds, in bytes.
const MaxValueLength = 1 << 20

// RejectedChange is a change the page refused for its size. It never holds the
// value.
type RejectedChange struct {
	Kind   changeset.Kind
	Node   changeset.NodeID
	Name   string // the attribute, property or style name; empty for text
	Length int
	Limit  string // "MaxValueLength"
}

// Error describes the refusal.
func (r *RejectedChange) Error() string {
	s := "oneapp: " + r.Kind.String()
	if r.Name != "" {
		s += " " + r.Name
	}
	return fmt.Sprintf("%s of %d bytes is over %s and was not applied", s, r.Length, r.Limit)
}

// limit drops the changes whose value is too large and reports them: the
// attribute or text keeps what it had, a new text node is made empty, and the
// rest of the set applies.
func (d *Document) limit(cs changeset.ChangeSet) changeset.ChangeSet {
	over := func(c *changeset.Change) bool { return len(c.Value) > MaxValueLength }
	i := slices.IndexFunc(cs.Changes, func(c changeset.Change) bool { return over(&c) })
	if i < 0 {
		return cs
	}
	kept := append([]changeset.Change(nil), cs.Changes[:i]...)
	for _, c := range cs.Changes[i:] {
		if !over(&c) {
			kept = append(kept, c)
			continue
		}
		if d.opts.OnRejected != nil {
			d.opts.OnRejected(&RejectedChange{Kind: c.Kind, Node: c.Node, Name: c.Name, Length: len(c.Value), Limit: "MaxValueLength"})
		}
		if c.Kind == changeset.CreateText {
			c.Value = ""
			kept = append(kept, c)
		}
	}
	cs.Changes = kept
	return cs
}
