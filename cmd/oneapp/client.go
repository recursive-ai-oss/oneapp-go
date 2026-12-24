package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/internal/harness"
)

// maxLine is the longest message line the harness protocol allows.
const maxLine = 1 << 20

// target is where an app listens.
type target struct {
	Address string `json:"address"`
	Token   string `json:"token,omitempty"`
	PID     int    `json:"pid,omitempty"`
	// Info is the discovery file the target came from.
	Info string `json:"info,omitempty"`
}

// readInfo reads a discovery file.
func readInfo(path string) (target, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return target{}, &noAppError{"cannot read the discovery file " + path + ": " + err.Error()}
	}
	var t target
	if err := json.Unmarshal(b, &t); err != nil || t.Address == "" {
		return target{}, &noAppError{path + " is not a discovery file (it needs an \"address\")"}
	}
	t.Info = path
	return t, nil
}

// resolve finds the app a command talks to: --app, ONEAPP_HARNESS_INFO, then
// the only running app.
func resolve(app string) (target, error) {
	if app == "" {
		app = os.Getenv("ONEAPP_HARNESS_INFO")
	}
	switch {
	case strings.HasPrefix(app, "unix:"), strings.HasPrefix(app, "tcp:"):
		return target{Address: app, Token: os.Getenv("ONEAPP_HARNESS_TOKEN")}, nil
	case app != "":
		return readInfo(app)
	}
	apps := running()
	switch len(apps) {
	case 0:
		return target{}, &noAppError{"no running app found; start one with `oneapp run` or pass --app"}
	case 1:
		return apps[0], nil
	}
	var list []string
	for _, a := range apps {
		list = append(list, fmt.Sprintf("pid %d (%s)", a.PID, a.Info))
	}
	return target{}, &noAppError{"more than one app is running (" + strings.Join(list, ", ") + "); choose with --app"}
}

// running lists the apps whose discovery files name a live process that
// accepts a connection, ordered by pid.
func running() []target {
	var out []target
	seen := map[string]bool{}
	for _, dir := range harness.Folders() {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, f := range files {
			if seen[f] {
				continue
			}
			seen[f] = true
			t, err := readInfo(f)
			if err != nil || t.PID <= 0 {
				continue
			}
			if !alive(t.PID) {
				continue
			}
			c, err := dial(t, 2*time.Second)
			if err != nil {
				continue
			}
			c.close()
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	// One app can have more than one discovery file; list it once.
	uniq := out[:0]
	for _, t := range out {
		if len(uniq) == 0 || uniq[len(uniq)-1].PID != t.PID {
			uniq = append(uniq, t)
		}
	}
	return uniq
}

// conn is one connection to an app: MCP over lines.
type conn struct {
	c  net.Conn
	r  *bufio.Reader
	id int
}

func dial(t target, wait time.Duration) (*conn, error) {
	network, addr := "", ""
	switch {
	case strings.HasPrefix(t.Address, "unix:"):
		network, addr = "unix", strings.TrimPrefix(t.Address, "unix:")
	case strings.HasPrefix(t.Address, "tcp:"):
		network, addr = "tcp", strings.TrimPrefix(t.Address, "tcp:")
	default:
		return nil, &noAppError{"the address " + t.Address + " is neither unix:PATH nor tcp:HOST:PORT"}
	}
	c, err := net.DialTimeout(network, addr, wait)
	if err != nil {
		return nil, &noAppError{"cannot connect to " + t.Address + ": " + err.Error()}
	}
	if network == "tcp" {
		// The first line of a TCP connection is the token.
		if _, err := io.WriteString(c, t.Token+"\n"); err != nil {
			c.Close()
			return nil, &noAppError{"sending the token to " + t.Address + ": " + err.Error()}
		}
	}
	return &conn{c: c, r: bufio.NewReaderSize(c, 64<<10)}, nil
}

func (c *conn) close() { c.c.Close() }

// readLine reads one message line, refusing one over the protocol's limit.
func (c *conn) readLine() ([]byte, error) { return readLimited(c.r, maxLine) }

func readLimited(r *bufio.Reader, max int) ([]byte, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > max {
			return nil, errors.New("a message line is longer than 1 MiB")
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			if len(line) > 0 && err == io.EOF {
				return line, nil
			}
			return nil, err
		}
		return line, nil
	}
}

type rpcReply struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call sends one request and waits for its reply, within timeout.
func (c *conn) call(method string, params any, timeout time.Duration) (json.RawMessage, error) {
	c.id++
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	_ = c.c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.c.Write(append(req, '\n')); err != nil {
		return nil, &noAppError{"the app closed the connection: " + err.Error()}
	}
	for {
		line, err := c.readLine()
		if err != nil {
			return nil, &noAppError{"the app closed the connection: " + err.Error()}
		}
		var rep rpcReply
		if json.Unmarshal(line, &rep) != nil || string(rep.ID) != fmt.Sprint(c.id) {
			continue
		}
		if rep.Error != nil {
			return nil, &failError{"rpc", rep.Error.Message}
		}
		return rep.Result, nil
	}
}

// open connects and performs the MCP handshake.
func open(t target) (*conn, error) {
	c, err := dial(t, 5*time.Second)
	if err != nil {
		return nil, err
	}
	if _, err := c.call("initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "oneapp", "version": "1"}}, 10*time.Second); err != nil {
		c.close()
		return nil, err
	}
	note, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	_, _ = c.c.Write(append(note, '\n'))
	return c, nil
}

// toolResult is the answer of tools/call.
type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError"`
}

func (r toolResult) text() string {
	var b strings.Builder
	for _, c := range r.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// callVerb calls one verb. A connection that closes before the reply is
// reported as {"closed":true}, which is what a verb that quits the app means.
func (c *conn) callVerb(verb string, args map[string]any, timeout time.Duration) (toolResult, error) {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := c.call("tools/call", map[string]any{"name": verb, "arguments": args}, timeout)
	if err != nil {
		var ne *noAppError
		if errors.As(err, &ne) && (verb == "quit" || verb == "close_window") {
			return toolResult{Content: []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}{{Type: "text", Text: `{"closed":true}`}}}, nil
		}
		return toolResult{}, err
	}
	var res toolResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return toolResult{}, &failError{"rpc", "the app's reply is not a tool result: " + err.Error()}
	}
	return res, nil
}
