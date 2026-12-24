// Package harness is the MCP listener that lets tools drive a running app:
// click, type, wait, look at the accessibility tree, capture pixels.
//
// The listener exists only in builds made with the build tag oneapp_debug.
// Without it Listen reports ErrDisabled and the package holds no network
// code, so a shipped app has nothing to switch on.
//
// The transport is MCP over the stdio framing: one JSON-RPC message per line,
// UTF-8, at most MaxLine bytes. A Unix socket lives in a private folder
// (mode 0700, the socket and the discovery file 0600); TCP binds 127.0.0.1
// only and the first line a client sends must be the token.
package harness

import (
	"encoding/json"
	"errors"
)

// ErrDisabled is returned by Listen in a build without the oneapp_debug tag.
var ErrDisabled = errors.New("harness: this build has no harness; build with -tags oneapp_debug")

// MaxLine is the longest message line, in bytes.
const MaxLine = 1 << 20

// MaxSocketPath is the longest Unix socket path a listener accepts: the size
// of a socket address on macOS (104 bytes with the terminator).
const MaxSocketPath = 103

// Tool describes one verb.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// Result is the answer to a tool call.
type Result struct {
	// Text is the JSON text of the answer, or of the error.
	Text string
	// IsError marks a tool error: Text is {"error":{"code","message"}}.
	IsError bool
	// Image, when set, is returned as an MCP image (PNG) after the text.
	Image []byte
	// After runs once the reply has been written (a quit verb ends the app after answering).
	After func()
}

// Handler runs the verbs. Call may block until the app's UI goroutine has run
// the verb; it is called from the connection's goroutine.
type Handler interface {
	Tools() []Tool
	Call(name string, args json.RawMessage) Result
}

// Config configures Listen.
type Config struct {
	// Address is "unix:auto" (or "1"), "unix:PATH" or "tcp:PORT".
	Address string
	// Version is the server version MCP reports.
	Version string
}
