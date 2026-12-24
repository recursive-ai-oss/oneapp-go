package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var appFlag = []string{"app", "window"}

func cmdApps(e *env, args []string) error {
	p, err := flags(nil, []string{"app"}).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) > 0 {
		return usagef("apps takes no arguments")
	}
	apps := running()
	if apps == nil {
		apps = []target{}
	}
	out := make([]map[string]any, 0, len(apps))
	for _, a := range apps {
		out = append(out, map[string]any{"pid": a.PID, "address": a.Address, "info": a.Info})
	}
	return printJSON(e.stdout, out)
}

// session resolves the app and opens it.
func session(p *parsed) (*conn, error) {
	t, err := resolve(p.flag["app"])
	if err != nil {
		return nil, err
	}
	return open(t)
}

func cmdTools(e *env, args []string) error {
	p, err := flags(nil, []string{"app"}).parse(args[1:])
	if err != nil {
		return err
	}
	c, err := session(p)
	if err != nil {
		return err
	}
	defer c.close()
	raw, err := c.call("tools/list", map[string]any{}, 30*time.Second)
	if err != nil {
		return err
	}
	return printJSON(e.stdout, string(raw))
}

func cmdCall(e *env, args []string) error {
	p, err := flags(nil, []string{"app", "window", "timeout"}).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) < 1 || len(p.pos) > 2 {
		return usagef("usage: oneapp call <verb> [json]")
	}
	verb := p.pos[0]
	a := map[string]any{}
	if len(p.pos) == 2 {
		if err := json.Unmarshal([]byte(p.pos[1]), &a); err != nil {
			return usagef("the arguments must be a JSON object: %v", err)
		}
	}
	if w, ok := p.flag["window"]; ok {
		a["window"] = windowValue(w)
	}
	return invoke(e, p, verb, a, 60*time.Second)
}

// windowValue turns --window into the verb's argument: ids are numbers.
func windowValue(s string) any {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return s
}

// invoke calls a verb and prints its answer; a tool error exits 1.
func invoke(e *env, p *parsed, verb string, a map[string]any, timeout time.Duration) error {
	c, err := session(p)
	if err != nil {
		return err
	}
	defer c.close()
	res, err := c.callVerb(verb, a, timeout)
	if err != nil {
		return err
	}
	if err := printVerb(e, res.text()); err != nil {
		return err
	}
	if res.IsError {
		return errSilent
	}
	return nil
}

// printVerb prints what a verb answered as the app wrote it, its names in the
// app's order; in a terminal it is indented for reading.
func printVerb(e *env, text string) error {
	if e.terminal {
		var b bytes.Buffer
		if json.Indent(&b, []byte(text), "", "  ") == nil {
			text = b.String()
		}
	}
	_, err := fmt.Fprintln(e.stdout, text)
	return err
}

// errSilent is a failure already reported on standard output.
var errSilent = &silentError{}

type silentError struct{}

func (*silentError) Error() string { return "the app reported an error" }

var verbFlags = map[string]flagSet{
	"query":        flags([]string{"hovered"}, append([]string{"limit"}, appFlag...)),
	"click":        flags(nil, append([]string{"index", "button", "at"}, appFlag...)),
	"double-click": flags(nil, append([]string{"index", "button", "at"}, appFlag...)),
	"hover":        flags(nil, append([]string{"index", "at"}, appFlag...)),
	"tap":          flags(nil, append([]string{"index", "at"}, appFlag...)),
	"swipe":        flags(nil, append([]string{"index", "at", "dx", "dy", "duration"}, appFlag...)),
	"type":         flags([]string{"clear"}, append([]string{"into", "index"}, appFlag...)),
	"press":        flags(nil, append([]string{"repeat"}, appFlag...)),
	"capture":      flags(nil, append([]string{"selector", "index", "source", "out"}, appFlag...)),
	"wait":         flags(nil, append([]string{"until", "text", "contains", "timeout", "ms", "index"}, appFlag...)),
}

// cmdVerb maps one of the convenience commands to its verb.
func cmdVerb(e *env, args []string) error {
	name := args[0]
	p, err := verbFlags[name].parse(args[1:])
	if err != nil {
		return err
	}
	a := map[string]any{}
	if w, ok := p.flag["window"]; ok {
		a["window"] = windowValue(w)
	}
	if n, ok, err := p.int("index"); err != nil {
		return err
	} else if ok {
		a["index"] = n
	}
	timeout := 60 * time.Second
	verb := strings.ReplaceAll(name, "-", "_")
	needSelector := func() error {
		if len(p.pos) != 1 {
			return usagef("usage: oneapp %s <selector>", name)
		}
		a["selector"] = p.pos[0]
		return nil
	}
	point := func() error {
		if at, ok := p.flag["at"]; ok {
			xs, ys, ok := strings.Cut(at, ",")
			x, ex := strconv.ParseFloat(strings.TrimSpace(xs), 64)
			y, ey := strconv.ParseFloat(strings.TrimSpace(ys), 64)
			if !ok || ex != nil || ey != nil {
				return usagef("--at needs X,Y in CSS pixels, such as --at 10,20")
			}
			if len(p.pos) > 0 {
				return usagef("give a selector or --at, not both")
			}
			a["x"], a["y"] = x, y
			return nil
		}
		return needSelector()
	}
	switch name {
	case "query":
		if err := needSelector(); err != nil {
			return err
		}
		if p.set["hovered"] {
			a["hovered"] = true
		}
		if n, ok, err := p.int("limit"); err != nil {
			return err
		} else if ok {
			a["limit"] = n
		}
	case "click", "double-click", "hover", "tap":
		if err := point(); err != nil {
			return err
		}
		if b, ok := p.flag["button"]; ok {
			a["button"] = b
		}
	case "swipe":
		if _, hasAt := p.flag["at"]; !hasAt && len(p.pos) == 0 {
			return usagef("usage: oneapp swipe <selector> or --at X,Y, with --dx and --dy")
		}
		if err := point(); err != nil {
			return err
		}
		for _, k := range []string{"dx", "dy"} {
			if v, ok, err := p.float(k); err != nil {
				return err
			} else if ok {
				a[k] = v
			}
		}
		if n, ok, err := p.int("duration"); err != nil {
			return err
		} else if ok {
			a["durationMs"] = n
		}
	case "type":
		if len(p.pos) != 1 {
			return usagef("usage: oneapp type <text> [--into <selector>] [--clear]")
		}
		a["text"] = p.pos[0]
		if s, ok := p.flag["into"]; ok {
			a["selector"] = s
		}
		if p.set["clear"] {
			a["clear"] = true
		}
	case "press":
		if len(p.pos) != 1 {
			return usagef("usage: oneapp press <keys>, such as Tab or Ctrl+A")
		}
		a["keys"] = p.pos[0]
		if n, ok, err := p.int("repeat"); err != nil {
			return err
		} else if ok {
			a["repeat"] = n
		}
	case "capture":
		if len(p.pos) != 0 {
			return usagef("usage: oneapp capture [--selector S] [--source S] [--out FILE]")
		}
		out := p.flag["out"]
		if out == "" {
			out = "capture.png"
		}
		abs, err := filepath.Abs(out)
		if err != nil {
			return err
		}
		a["path"] = abs
		if s, ok := p.flag["selector"]; ok {
			a["selector"] = s
		}
		if s, ok := p.flag["source"]; ok {
			a["source"] = s
		}
	case "wait":
		ms, hasMS, err := p.int("ms")
		if err != nil {
			return err
		}
		if hasMS {
			if len(p.pos) != 0 {
				return usagef("--ms takes no selector")
			}
			a["ms"] = ms
			timeout = time.Duration(ms)*time.Millisecond + 30*time.Second
			break
		}
		if err := needSelector(); err != nil {
			return err
		}
		for flag, key := range map[string]string{"until": "until", "text": "text", "contains": "textContains"} {
			if v, ok := p.flag[flag]; ok {
				a[key] = v
			}
		}
		if n, ok, err := p.int("timeout"); err != nil {
			return err
		} else if ok {
			a["timeoutMs"] = n
			timeout = time.Duration(n)*time.Millisecond + 30*time.Second
		} else {
			timeout = 40 * time.Second
		}
	}
	return invoke(e, p, verb, a, timeout)
}

// cmdMCP bridges standard input and output to the app: one JSON-RPC message
// per line each way. It ends when input ends and every request that was sent
// has been answered (or after a few seconds of silence).
func cmdMCP(e *env, args []string) error {
	p, err := flags(nil, []string{"app"}).parse(args[1:])
	if err != nil {
		return err
	}
	t, err := resolve(p.flag["app"])
	if err != nil {
		return err
	}
	c, err := dial(t, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.close()
	var mu sync.Mutex
	pending := map[string]bool{}
	done := make(chan struct{})
	out := bufio.NewWriter(e.stdout)
	go func() {
		defer close(done)
		for {
			line, err := c.readLine()
			if err != nil {
				return
			}
			mu.Lock()
			var m struct {
				ID json.RawMessage `json:"id"`
			}
			if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 {
				delete(pending, string(m.ID))
			}
			out.Write(line)
			out.Flush()
			mu.Unlock()
		}
	}()
	in := bufio.NewReaderSize(e.stdin, 64<<10)
	for {
		line, err := readLimited(in, maxLine)
		if err != nil {
			break
		}
		line = []byte(strings.TrimRight(string(line), "\r\n"))
		if len(line) == 0 {
			continue
		}
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(line, &m) == nil && len(m.ID) > 0 && m.Method != "" {
			mu.Lock()
			pending[string(m.ID)] = true
			mu.Unlock()
		}
		if _, err := c.c.Write(append(line, '\n')); err != nil {
			return &noAppError{"the app closed the connection: " + err.Error()}
		}
	}
	deadline := time.After(10 * time.Second)
	for {
		mu.Lock()
		n := len(pending)
		mu.Unlock()
		if n == 0 {
			return nil
		}
		select {
		case <-done:
			return nil
		case <-deadline:
			fmt.Fprintln(os.Stderr, "oneapp mcp: the app did not answer every request")
			return nil
		case <-time.After(50 * time.Millisecond):
		}
	}
}
