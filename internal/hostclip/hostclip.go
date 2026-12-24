// Package hostclip is where a host registers the system clipboard for the
// kit's text components, which cannot reach it through the change-set
// protocol. The native host sets it when an app starts and the browser build
// sets it from the page's clipboard; components fall back to a private
// in-process clipboard when neither did.
package hostclip

import "sync"

var (
	mu    sync.RWMutex
	read  func(func(string))
	write func(string)
)

// Set registers the system clipboard. read calls its argument with the text,
// now or later (the browser's clipboard is asynchronous), on the thread the
// components run on; write replaces the text. Either may be nil.
func Set(r func(func(string)), w func(string)) {
	mu.Lock()
	read, write = r, w
	mu.Unlock()
}

// Read asks the registered clipboard for its text and reports whether there
// is one to ask.
func Read(fn func(string)) bool {
	mu.RLock()
	r := read
	mu.RUnlock()
	if r == nil {
		return false
	}
	r(fn)
	return true
}

// Write puts text on the registered clipboard and reports whether there is one.
func Write(s string) bool {
	mu.RLock()
	w := write
	mu.RUnlock()
	if w == nil {
		return false
	}
	w(s)
	return true
}
