//go:build oneapp_debug

package harness

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestReadLineLimit(t *testing.T) {
	// A line just over the limit without a newline must fail without waiting for more bytes.
	pr, pw := io.Pipe()
	go pw.Write(bytes.Repeat([]byte("a"), 100)) // never followed by a newline or EOF
	r := bufio.NewReaderSize(pr, 64)
	done := make(chan error, 1)
	go func() { _, err := readLine(r, 50); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, errTooLong) {
			t.Fatalf("got %v, want errTooLong", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("readLine blocked past the limit")
	}
	line, err := readLine(bufio.NewReader(strings.NewReader("ab\ncd\n")), 10)
	if err != nil || string(line) != "ab" {
		t.Fatalf("got %q %v", line, err)
	}
}

type noTools struct{}

func (noTools) Tools() []Tool                       { return nil }
func (noTools) Call(string, json.RawMessage) Result { return Result{} }

func TestOversizeReply(t *testing.T) {
	srv, err := Listen(Config{Address: "tcp:0"}, noTools{})
	if err != nil {
		t.Skip(err)
	}
	defer srv.Close()
	c, err := net.Dial("tcp", strings.TrimPrefix(srv.Address(), "tcp:"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte(srv.token + "\n"))
	go c.Write(bytes.Repeat([]byte("x"), MaxLine+10))
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	b, _ := io.ReadAll(c)
	if !strings.Contains(string(b), "larger than the limit") {
		t.Fatalf("no limit reply: %q", b)
	}
}
