//go:build oneapp_debug

package harness

import (
	"encoding/json"
	"testing"
)

type nullHandler struct{}

func (nullHandler) Tools() []Tool { return nil }
func (nullHandler) Call(name string, args json.RawMessage) Result {
	return Result{Text: string(args)}
}

// FuzzHandle feeds request lines to the transport: whatever arrives, the
// server answers or ignores it without panicking.
func FuzzHandle(f *testing.F) {
	f.Add([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"click","arguments":{"selector":"#a"}}}`))
	f.Add([]byte(`{"jsonrpc":"2.0","method":"tools/call","params":{}}`))
	f.Add([]byte(`[`))
	s := &Server{h: nullHandler{}}
	f.Fuzz(func(t *testing.T, line []byte) {
		s.handle(line, func(v any) {
			if _, err := json.Marshal(v); err != nil {
				t.Fatalf("answer cannot be encoded: %v", err)
			}
		})
	})
}
