package oneapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// A capture asked for before the window's first frame draws it first, rather
// than answering from a rasterisation of the page.
func TestWindowCaptureBeforeFirstFrame(t *testing.T) {
	a, err := New(WithHeadless(true), WithHTML(`<p>x</p>`), WithSize(100, 80))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	res := a.newHandler().verbs["capture"]
	out, err := res.run(&call{app: a, win: a.Main(), args: map[string]json.RawMessage{"source": json.RawMessage(`"window"`)}})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(imageResult).meta.(map[string]any)["source"]; !strings.HasPrefix(got.(string), "window") {
		t.Errorf("source %v, want window", got)
	}
}
