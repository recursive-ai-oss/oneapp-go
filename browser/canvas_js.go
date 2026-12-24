//go:build js && wasm

package browser

import (
	"strings"
	"syscall/js"

	"recursiveai.org/go/oneui/changeset"
)

// CanvasElement lets canvas.Of reach a component's canvas element; slot holds
// its drawing context. This package does not import canvas, so programs that
// draw nothing do not carry it.
func (s commitSink) CanvasElement(id changeset.NodeID) (js.Value, *any) {
	for n := range s.px.canvases {
		if !s.px.node(n).Truthy() {
			delete(s.px.canvases, n)
		}
	}
	el := s.px.node(id)
	if !el.Truthy() || !strings.EqualFold(el.Get("nodeName").String(), "canvas") {
		return js.Undefined(), nil
	}
	if s.px.canvases == nil {
		s.px.canvases = map[changeset.NodeID]*any{}
	}
	if s.px.canvases[id] == nil {
		s.px.canvases[id] = new(any)
	}
	return el, s.px.canvases[id]
}
