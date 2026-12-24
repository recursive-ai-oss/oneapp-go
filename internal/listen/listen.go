// Package listen keeps lists of listener functions that can be removed again.
package listen

import (
	"iter"
	"slices"
	"sync"
	"sync/atomic"
)

// List is a list of listeners in the order they were added. The zero value is
// empty and ready, and it is safe for concurrent use.
type List[F any] struct {
	mu      sync.Mutex
	entries []*entry[F]
}

type entry[F any] struct {
	fn      F
	removed atomic.Bool
}

// Add appends fn and returns the function that takes it off again, which may be
// called more than once.
func (l *List[F]) Add(fn F) (remove func()) {
	e := &entry[F]{fn: fn}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	return func() {
		if e.removed.Swap(true) {
			return
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		// A copy, so that a range under way keeps its own slice.
		l.entries = slices.DeleteFunc(slices.Clone(l.entries), func(x *entry[F]) bool { return x == e })
	}
}

// Len reports how many listeners there are.
func (l *List[F]) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

// All yields the listeners there are when the range begins. One removed while
// it runs, by an earlier listener for instance, is not yielded after that.
func (l *List[F]) All() iter.Seq[F] {
	l.mu.Lock()
	entries := l.entries
	l.mu.Unlock()
	return func(yield func(F) bool) {
		for _, e := range entries {
			if !e.removed.Load() && !yield(e.fn) {
				return
			}
		}
	}
}
