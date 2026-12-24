//go:build !(js && wasm)

package canvas

import (
	"fmt"

	"recursiveai.org/go/oneui/changeset"
)

func elementOf(any, changeset.NodeID, []Option) (*Context, error) {
	return nil, fmt.Errorf("%w: the component's host has no canvases", ErrNotCanvas)
}
