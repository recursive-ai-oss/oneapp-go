package oneapp

import (
	"context"
	"runtime"
)

// later runs work off the UI goroutine and done, when there is one, on it. An
// answer that needs no waiting (inline) is given before later returns.
func later[T any](a *App, inline bool, work func(context.Context) (T, error), done func(T, error)) {
	if inline {
		v, err := work(a.life)
		if done != nil {
			done(v, err)
		}
		return
	}
	a.Go(func(ctx context.Context) func() {
		v, err := work(ctx)
		if done == nil {
			return nil
		}
		return func() { done(v, err) }
	})
}

// laterErr is later for work whose only answer is an error.
func laterErr(a *App, inline bool, work func(context.Context) error, done func(error)) {
	var then func(struct{}, error)
	if done != nil {
		then = func(_ struct{}, err error) { done(err) }
	}
	later(a, inline, func(ctx context.Context) (struct{}, error) { return struct{}{}, work(ctx) }, then)
}

// serial keeps background work in the order it was asked for. The UI goroutine
// owns it.
type serial struct{ last chan struct{} }

// inOrder wraps work to start once everything queued on s before it is done.
// The result must be run, or what is queued after it never starts.
func inOrder[T any](s *serial, work func(context.Context) (T, error)) func(context.Context) (T, error) {
	before, mine := s.last, make(chan struct{})
	s.last = mine
	return func(ctx context.Context) (T, error) {
		defer close(mine)
		if before != nil {
			<-before
		}
		return work(ctx)
	}
}

// errorOnly drops the placeholder result of work that only fails or does not.
func errorOnly(work func(context.Context) (struct{}, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		_, err := work(ctx)
		return err
	}
}

// enterUI marks the calling goroutine as the one inside the loop until leave is
// called, so that Do and Close can tell a call from a callback apart.
func (a *App) enterUI() (leave func()) {
	before := a.ui.Swap(goroutineID())
	return func() { a.ui.Store(before) }
}

// inLoopCall reports whether the caller is running inside the loop.
func (a *App) inLoopCall() bool { return a.ui.Load() == goroutineID() }

// goroutineID reads the number in the "goroutine N [running]:" that starts a
// stack trace; the runtime offers no other way to ask which goroutine this is.
func goroutineID() (id uint64) {
	var b [32]byte
	s := b[:runtime.Stack(b[:], false)]
	for _, c := range s[min(len("goroutine "), len(s)):] {
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + uint64(c-'0')
	}
	return id
}
