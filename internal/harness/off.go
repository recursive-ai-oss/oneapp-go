//go:build !oneapp_debug

package harness

// Server is a running listener. In a build without the debug tag none exists.
type Server struct{}

// Listen always fails with ErrDisabled in a build without the oneapp_debug tag.
func Listen(cfg Config, h Handler) (*Server, error) { return nil, ErrDisabled }

// Address returns the address the listener is on.
func (s *Server) Address() string { return "" }

// Close stops the listener.
func (s *Server) Close() {}

// Enabled reports whether this build can listen.
const Enabled = false
