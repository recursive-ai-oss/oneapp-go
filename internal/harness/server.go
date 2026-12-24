//go:build oneapp_debug

package harness

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Enabled reports whether this build can listen.
const Enabled = true

const (
	tokenWait = 5 * time.Second
	tokenMax  = 256
)

// Server is a running listener.
type Server struct {
	ln      net.Listener
	addr    string
	token   string
	h       Handler
	version string
	files   []string
	mu      sync.Mutex
	conns   map[net.Conn]bool
	closed  bool
}

// Address returns the address the listener is on: "unix:PATH" or "tcp:127.0.0.1:PORT".
func (s *Server) Address() string { return s.addr }

// Listen starts the listener. It returns an error saying why when it cannot
// (a socket path that is too long, a folder others can read); the caller
// should refuse to start rather than run without what was asked for.
func Listen(cfg Config, h Handler) (*Server, error) {
	s := &Server{h: h, version: cfg.Version, conns: map[net.Conn]bool{}}
	if s.version == "" {
		s.version = "0.0.0"
	}
	addr := cfg.Address
	info := os.Getenv("ONEAPP_HARNESS_INFO")
	switch {
	case addr == "1" || addr == "unix:auto":
		dir, err := PrivateFolder()
		if err != nil {
			return nil, err
		}
		path := filepath.Join(dir, strconv.Itoa(os.Getpid())+".sock")
		if err := s.listenUnix(path); err != nil {
			return nil, err
		}
		if info == "" {
			info = filepath.Join(dir, strconv.Itoa(os.Getpid())+".json")
		}
	case strings.HasPrefix(addr, "unix:"):
		path := strings.TrimPrefix(addr, "unix:")
		if len(path) > MaxSocketPath {
			return nil, fmt.Errorf("harness: the socket path %q is %d bytes; a Unix socket address holds at most %d", path, len(path), MaxSocketPath)
		}
		if err := s.listenUnix(path); err != nil {
			return nil, err
		}
	case strings.HasPrefix(addr, "tcp:"):
		port := strings.TrimPrefix(addr, "tcp:")
		if _, err := strconv.Atoi(port); err != nil {
			return nil, fmt.Errorf("harness: %q is not a TCP port", port)
		}
		ln, err := net.Listen("tcp4", "127.0.0.1:"+port)
		if err != nil {
			return nil, fmt.Errorf("harness: %w", err)
		}
		s.ln = ln
		s.addr = "tcp:" + ln.Addr().String()
		s.token = os.Getenv("ONEAPP_HARNESS_TOKEN")
		if s.token == "" {
			b := make([]byte, 24)
			if _, err := rand.Read(b); err != nil {
				ln.Close()
				return nil, err
			}
			s.token = hex.EncodeToString(b)
		}
		if info == "" {
			dir, err := PrivateFolder()
			if err != nil {
				ln.Close()
				return nil, err
			}
			info = filepath.Join(dir, strconv.Itoa(os.Getpid())+".json")
		}
	default:
		return nil, fmt.Errorf("harness: %q is not unix:auto, unix:PATH or tcp:PORT", addr)
	}
	if info == "" { // an explicit socket path still gets a discovery file where tools look, if the folder allows
		if dir, err := PrivateFolder(); err == nil {
			info = filepath.Join(dir, strconv.Itoa(os.Getpid())+".json")
		}
	}
	doc := map[string]any{"pid": os.Getpid(), "address": s.addr}
	if s.token != "" {
		doc["token"] = s.token
	}
	b, _ := json.Marshal(doc)
	if info != "" {
		if err := os.WriteFile(info, b, 0o600); err != nil {
			s.ln.Close()
			return nil, fmt.Errorf("harness: discovery file: %w", err)
		}
		_ = os.Chmod(info, 0o600)
		s.files = append(s.files, info)
		// A discovery file the caller placed is not where `oneapp apps` looks,
		// so the app is listed in the private folder as well (best effort).
		if dir, err := PrivateFolder(); err == nil {
			if def := filepath.Join(dir, strconv.Itoa(os.Getpid())+".json"); def != info {
				if os.WriteFile(def, b, 0o600) == nil {
					_ = os.Chmod(def, 0o600)
					s.files = append(s.files, def)
				}
			}
		}
	}
	go s.accept()
	return s, nil
}

func (s *Server) listenUnix(path string) error {
	if len(path) > MaxSocketPath {
		return fmt.Errorf("harness: the socket path %q is %d bytes; a Unix socket address holds at most %d", path, len(path), MaxSocketPath)
	}
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return fmt.Errorf("harness: %w", err)
	}
	_ = os.Chmod(path, 0o600)
	s.ln = ln
	s.addr = "unix:" + path
	s.files = append(s.files, path)
	return nil
}

// Close stops the listener, ends every connection and removes the files.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	if s.ln != nil {
		s.ln.Close()
	}
	for _, f := range s.files {
		os.Remove(f)
	}
}

func (s *Server) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			c.Close()
			return
		}
		s.conns[c] = true
		s.mu.Unlock()
		go s.serve(c)
	}
}

var errTooLong = errors.New("line too long")

// readLine reads up to max bytes of a line without the newline; a longer line is errTooLong.
// The limit is checked against what is buffered before blocking for more, so a peer that
// sends more than max bytes without a newline gets its answer instead of a stall.
func readLine(r *bufio.Reader, max int) ([]byte, error) {
	var out []byte
	for {
		if _, err := r.Peek(1); err != nil {
			return out, err
		}
		n := r.Buffered()
		buf, _ := r.Peek(n)
		if i := bytes.IndexByte(buf, '\n'); i >= 0 {
			n = i + 1
		}
		if len(out)+n > max+1 {
			return nil, errTooLong
		}
		out = append(out, buf[:n]...)
		r.Discard(n)
		if out[len(out)-1] == '\n' {
			return out[:len(out)-1], nil
		}
	}
}

func (s *Server) serve(c net.Conn) {
	defer func() {
		c.Close()
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()
	r := bufio.NewReaderSize(c, 64<<10)
	if s.token != "" {
		_ = c.SetReadDeadline(time.Now().Add(tokenWait))
		line, err := readLine(r, tokenMax)
		if err != nil || subtle.ConstantTimeCompare(line, []byte(s.token)) != 1 {
			return
		}
		_ = c.SetReadDeadline(time.Time{})
	}
	var wmu sync.Mutex
	write := func(v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		wmu.Lock()
		defer wmu.Unlock()
		c.Write(append(b, '\n'))
	}
	for {
		line, err := readLine(r, MaxLine)
		if errors.Is(err, errTooLong) {
			write(rpcError(nil, -32600, fmt.Sprintf("the message is larger than the limit of %d bytes", MaxLine)))
			// Half-close and drain briefly so the client reads the reply instead of a reset.
			if tc, ok := c.(interface{ CloseWrite() error }); ok {
				tc.CloseWrite()
			}
			_ = c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			io.Copy(io.Discard, io.LimitReader(c, 8<<20))
			return
		}
		if len(line) > 0 {
			if !s.handle(line, write) {
				return
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return
			}
			return
		}
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func rpcError(id json.RawMessage, code int, msg string) map[string]any {
	var i any
	if len(id) > 0 {
		i = id
	}
	return map[string]any{"jsonrpc": "2.0", "id": i, "error": map[string]any{"code": code, "message": msg}}
}

func (s *Server) handle(line []byte, write func(any)) bool {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		write(rpcError(nil, -32700, "parse error: "+err.Error()))
		return true
	}
	notification := len(req.ID) == 0
	reply := func(result any) {
		if !notification {
			write(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
		}
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2024-11-05"
		}
		reply(map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "oneapp", "version": s.version}})
	case "ping":
		reply(map[string]any{})
	case "tools/list":
		reply(map[string]any{"tools": s.h.Tools()})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
			if !notification {
				write(rpcError(req.ID, -32602, "tools/call needs a name and arguments"))
			}
			return true
		}
		res := s.h.Call(p.Name, p.Arguments)
		content := []map[string]any{{"type": "text", "text": res.Text}}
		if len(res.Image) > 0 {
			content = append(content, map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(res.Image), "mimeType": "image/png"})
		}
		reply(map[string]any{"content": content, "isError": res.IsError})
		if res.After != nil {
			res.After()
		}
	default:
		if !notification {
			write(rpcError(req.ID, -32601, "method not found: "+req.Method))
		}
	}
	return true
}
