package settings

import (
	"io/fs"
	"slices"
	"sync"
)

// Memory is a [Storage] that keeps documents for as long as the program runs,
// for tests and for an app that must leave nothing behind. The zero value is
// empty and ready; it is safe for concurrent use.
type Memory struct {
	mu   sync.Mutex
	docs map[string][]byte
}

// Read returns a copy of the document, or fs.ErrNotExist.
func (m *Memory) Read(name string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.docs[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return slices.Clone(d), nil
}

// Write keeps a copy of data under name. It does not fail.
func (m *Memory) Write(name string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.docs == nil {
		m.docs = map[string][]byte{}
	}
	m.docs[name] = slices.Clone(data)
	return nil
}
