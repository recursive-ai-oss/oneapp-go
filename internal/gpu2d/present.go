package gpu2d

import (
	"context"
	"fmt"
	"image"

	"recursiveai.org/go/onegpu"
)

// CopyTo draws the whole frame into dst, texel for texel. dst is a render
// target of the frame's size in any color format, such as the BGRA8 backbuffer
// of a swapchain, which a plain texture copy could not convert to.
func (r *Renderer) CopyTo(ctx context.Context, dst *onegpu.Texture) error {
	if dst == nil || int(dst.Width()) != r.w || int(dst.Height()) != r.h {
		return fmt.Errorf("gpu2d: copy target is not %dx%d", r.w, r.h)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	full := image.Rect(0, 0, r.w, r.h)
	quad := f4(0, 0, float64(r.w), float64(r.h))
	all := []instance{{quad: quad, rect: quad, m0: f4(1, 0, 0, 1), m1: f4(0, 0, 1, kindReplace), p2: f4(0, 0, 1, 1)}}
	segs := []segment{{batches: []batch{{scissor: full, tex: r.frame, nearest: true, opaque: true, count: 1}}}}
	return r.submit(ctx, dst, all, segs)
}
