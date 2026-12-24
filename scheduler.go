package oneapp

import (
	"container/heap"
	"time"

	"recursiveai.org/go/oneui"
)

// scheduler runs component timers on the UI goroutine from the app loop; it
// implements oneui.Scheduler. Timers cost nothing while none is due: the loop
// sleeps in the window system until the earliest one.
type scheduler struct {
	h   timerHeap
	seq int
}

type timerItem struct {
	due  time.Time
	seq  int
	fn   func()
	done bool
}

type timerHeap []*timerItem

func (h timerHeap) Len() int { return len(h) }
func (h timerHeap) Less(i, j int) bool {
	if h[i].due.Equal(h[j].due) {
		return h[i].seq < h[j].seq
	}
	return h[i].due.Before(h[j].due)
}
func (h timerHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *timerHeap) Push(x any)   { *h = append(*h, x.(*timerItem)) }
func (h *timerHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[:n-1]
	return x
}

// Schedule implements oneui.Scheduler.
func (s *scheduler) Schedule(delay time.Duration, fn func()) *oneui.Timer {
	s.seq++
	it := &timerItem{due: time.Now().Add(delay), seq: s.seq, fn: fn}
	heap.Push(&s.h, it)
	return oneui.NewTimer(func() bool {
		if it.done {
			return false
		}
		it.done = true
		return true
	})
}

func (s *scheduler) runDue(now time.Time) {
	for len(s.h) > 0 {
		it := s.h[0]
		if it.done {
			heap.Pop(&s.h)
			continue
		}
		if it.due.After(now) {
			return
		}
		heap.Pop(&s.h)
		it.done = true
		it.fn()
	}
}

func (s *scheduler) next() (time.Time, bool) {
	for len(s.h) > 0 {
		if s.h[0].done {
			heap.Pop(&s.h)
			continue
		}
		return s.h[0].due, true
	}
	return time.Time{}, false
}
