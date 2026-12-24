package oneapp

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

var (
	fuzzOnce sync.Once
	fuzzH    *handler
)

// fuzzApp runs one headless app for all fuzz iterations.
func fuzzApp(tb testing.TB) *handler {
	fuzzOnce.Do(func() {
		a, err := New(WithHeadless(true), WithID("org.example.fuzz"), WithHTML(`<body><button id="b">b</button><input id="i"><div id="d" style="height:40px">d</div></body>`))
		if err != nil {
			tb.Fatal(err)
		}
		fuzzH = a.newHandler()
		ready := make(chan struct{})
		go func() {
			if err := a.Start(context.Background()); err != nil {
				tb.Error(err)
			}
			close(ready)
			for {
				if running, err := a.Step(context.Background(), -1); err != nil || !running {
					return
				}
			}
		}()
		<-ready
	})
	return fuzzH
}

// FuzzVerbArguments calls every harness verb with arbitrary JSON arguments:
// an argument the verb does not understand is an error result, never a panic
// or a hang.
func FuzzVerbArguments(f *testing.F) {
	f.Add(uint8(0), []byte(`{"selector":"#b"}`))
	f.Add(uint8(3), []byte(`{"selector":"#i","text":"x"}`))
	f.Add(uint8(5), []byte(`{"selector":"[","window":99}`))
	f.Add(uint8(7), []byte(`null`))
	f.Fuzz(func(t *testing.T, which uint8, args []byte) {
		h := fuzzApp(t)
		tools := h.Tools()
		tool := tools[int(which)%len(tools)]
		switch tool.Name {
		case "quit", "close_window", "wait", "resize", "reload", "capture", "speech":
			return // ends the app, sleeps by design, or writes files
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.Call(tool.Name, json.RawMessage(args))
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s hung on %q", tool.Name, args)
		}
	})
}
