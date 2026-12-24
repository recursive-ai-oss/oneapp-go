//go:build darwin && !ios && arm64

package present

import (
	"context"
	"errors"

	"recursiveai.org/go/oneapp/internal/gpu2d"
	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/oneplatform"
)

// nativeTarget is a window that hands out its native handle.
type nativeTarget interface {
	NativeHandle() oneplatform.Handle
}

// layerScreen shows frames through a swapchain on the window's CAMetalLayer,
// so a frame stays on the graphics device.
type layerScreen struct {
	chain *onegpu.Swapchain
	w, h  int
}

// newScreen returns the swapchain of t's layer, or nil when t has none and
// frames go through its pixel path.
func newScreen(dev *onegpu.Device, t Target) (screen, error) {
	n, ok := t.(nativeTarget)
	if !ok {
		return nil, nil
	}
	h := n.NativeHandle()
	if h.Kind != oneplatform.BackendCocoa || h.Window == 0 {
		return nil, nil
	}
	w, ht := t.PixelSize()
	chain, err := dev.NewSwapchain(onegpu.SurfaceFromMetalLayer(onegpu.CocoaLayer(h.Window)),
		onegpu.SwapchainDesc{Width: uint32(max(w, 1)), Height: uint32(max(ht, 1))})
	if err != nil {
		return nil, err
	}
	return &layerScreen{chain: chain, w: w, h: ht}, nil
}

// show copies the renderer's whole frame to the next backbuffer: a swapchain's
// backbuffers take turns, so the damaged part alone would leave stale pixels.
func (s *layerScreen) show(ctx context.Context, r *gpu2d.Renderer) error {
	w, h := r.Size()
	if w != s.w || h != s.h {
		if err := s.chain.Resize(uint32(w), uint32(h)); err != nil {
			return err
		}
		s.w, s.h = w, h
	}
	// The layer has no free backbuffer only while the window system holds them
	// all; one more wait covers that.
	for try := 0; ; try++ {
		tex, err := s.chain.Acquire(ctx)
		if errors.Is(err, onegpu.ErrFrameSkipped) {
			if try == 0 {
				continue
			}
			return nil // not shown; the next frame is copied whole
		}
		if err != nil {
			return err
		}
		if int(tex.Width()) != w || int(tex.Height()) != h {
			// The window changed size since the frame was laid out; its resize
			// event brings a frame of the new size.
			return s.chain.Present()
		}
		if err := r.CopyTo(ctx, tex); err != nil {
			return err
		}
		return s.chain.Present()
	}
}

func (s *layerScreen) close() { s.chain.Close() }
