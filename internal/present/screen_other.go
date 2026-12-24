//go:build !darwin || ios || !arm64

package present

import "recursiveai.org/go/onegpu"

// newScreen returns nil: there is no swapchain path here and frames go
// through the window's pixel path.
func newScreen(*onegpu.Device, Target) (screen, error) { return nil, nil }
