package gpu2d

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"slices"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

// Draw redraws region (device pixels; empty means the whole frame) of the
// frame from l: the region is cleared to the background and every item that
// touches it is drawn, so the pixels equal those of a full draw. Pixels
// outside the region are not touched.
//
// ctx bounds the CPU rasterizer and the texture writes. A lost device is
// reported as an error matching onegpu.ErrDeviceLost; the renderer cannot be
// used after that and must be replaced.
func (r *Renderer) Draw(ctx context.Context, l *onerender.DisplayList, region image.Rectangle) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := l.Validate(); err != nil {
		return fmt.Errorf("gpu2d: %w", err)
	}
	full := image.Rect(0, 0, r.w, r.h)
	if region.Empty() {
		region = full
	}
	region = region.Intersect(full)
	if region.Empty() {
		return nil
	}
	r.stats = Stats{}
	f := &frame{r: r, ctx: ctx, l: l, region: region, dpr: r.opt.DevicePixelRatio}
	for try := 0; ; try++ {
		f.insts, f.patches, f.restart = f.insts[:0], f.patches[:0], false
		f.walk()
		if !f.restart {
			break
		}
		// A table or the atlas filled up: start both over, and walk once more.
		r.stats.Restarts++
		r.atlas.flush()
		clear(r.lut.rows)
		r.lut.next = 0
		if try == 1 {
			// The frame needs more than the tables hold: the CPU rasterizer draws it.
			f.insts = f.insts[:0]
			f.segs = append(f.segs[:0], segment{})
			f.patches = append(f.patches[:0], region)
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	patches := mergeRects(f.patches)
	r.stats.Instances, r.stats.Patched = len(f.insts), len(patches)

	// The CPU rasterizer's regions go last, over the native items.
	if len(patches) > 0 {
		if r.cpu == nil {
			r.cpu = image.NewNRGBA(full)
		}
		ro := raster.Options{DevicePixelRatio: r.opt.DevicePixelRatio, Background: r.opt.Background, Images: r.opt.Images}
		for _, p := range patches {
			if err := raster.DrawRegionContext(ctx, r.cpu, p, l, ro); err != nil {
				return fmt.Errorf("gpu2d: patch: %w", err)
			}
			if err := r.writeRegion(ctx, r.patch, p.Min.X, p.Min.Y, r.cpu.SubImage(p).(*image.NRGBA)); err != nil {
				return fmt.Errorf("gpu2d: patch: %w", err)
			}
		}
	}

	// The background first, the patches last.
	bg := r.opt.Background
	clearIn := instance{
		quad: f4(float64(region.Min.X), float64(region.Min.Y), float64(region.Max.X), float64(region.Max.Y)),
		rect: f4(float64(region.Min.X), float64(region.Min.Y), float64(region.Dx()), float64(region.Dy())),
		m0:   f4(1, 0, 0, 1), m1: f4(0, 0, 1, kindClear),
		color: [4]float32{float32(bg.R) / 255, float32(bg.G) / 255, float32(bg.B) / 255, 1},
	}
	all := make([]instance, 0, len(f.insts)+1+len(patches))
	all = append(all, clearIn)
	all = append(all, f.insts...)
	segs := f.segs
	for i := range segs {
		for j := range segs[i].batches {
			segs[i].batches[j].first++
		}
	}
	segs[0].batches = append([]batch{{scissor: region, opaque: true, first: 0, count: 1}}, segs[0].batches...)
	fw, fh := float64(r.w), float64(r.h)
	last := &segs[len(segs)-1]
	for _, p := range patches {
		all = append(all, instance{
			quad: f4(float64(p.Min.X), float64(p.Min.Y), float64(p.Max.X), float64(p.Max.Y)),
			rect: f4(float64(p.Min.X), float64(p.Min.Y), float64(p.Dx()), float64(p.Dy())),
			m0:   f4(1, 0, 0, 1), m1: f4(0, 0, 1, kindReplace),
			p2: f4(float64(p.Min.X)/fw, float64(p.Min.Y)/fh, float64(p.Max.X)/fw, float64(p.Max.Y)/fh),
		})
		last.batches = append(last.batches, batch{scissor: p, tex: r.patch, nearest: true, opaque: true, first: len(all) - 1, count: 1})
	}
	n := 0
	for _, sg := range segs {
		n += len(sg.batches)
	}
	r.stats.Batches, r.stats.Passes = n, len(segs)
	return r.submit(ctx, r.frame, all, segs)
}

// submit uploads the instances and records one pass per segment.
func (r *Renderer) submit(ctx context.Context, frame *onegpu.Texture, all []instance, segs []segment) error {
	if len(all) > maxInst {
		return fmt.Errorf("gpu2d: %d quads in one frame", len(all))
	}
	if err := r.ensureVBuf(len(all)); err != nil {
		return err
	}
	need := len(all) * instanceBytes
	if cap(r.scratch) < need {
		r.scratch = make([]byte, need)
	}
	buf := r.scratch[:need]
	for i := range all {
		all[i].put(buf[i*instanceBytes:])
	}
	if err := r.dev.WriteBuffer(ctx, r.vbuf, 0, buf); err != nil {
		return fmt.Errorf("gpu2d: %w", err)
	}
	enc, err := r.dev.NewEncoder()
	if err != nil {
		return fmt.Errorf("gpu2d: %w", err)
	}
	for _, sg := range segs {
		target := sg.target
		if target == nil {
			target = frame
		}
		if len(sg.batches) == 0 && !sg.clear {
			continue
		}
		att := onegpu.ColorAttachment{Texture: target, Load: onegpu.LoadKeep, Store: onegpu.StoreKeep}
		if sg.clear {
			att.Load = onegpu.LoadClear // transparent
		}
		pass, err := enc.BeginRenderPass(onegpu.RenderPassDesc{Colors: []onegpu.ColorAttachment{att}})
		if err != nil {
			return fmt.Errorf("gpu2d: %w", err)
		}
		if err := r.record(pass, target, sg); err != nil {
			return err
		}
		if err := pass.End(); err != nil {
			return fmt.Errorf("gpu2d: %w", err)
		}
	}
	if err := r.dev.Submit(ctx, enc); err != nil {
		return fmt.Errorf("gpu2d: %w", err)
	}
	return nil
}

// record draws the batches of one segment.
func (r *Renderer) record(pass *onegpu.RenderPass, target *onegpu.Texture, sg segment) error {
	var pc [32]byte
	put := func(i int, v float32) { binary.LittleEndian.PutUint32(pc[4*i:], math.Float32bits(v)) }
	put(0, float32(target.Width()))
	put(1, float32(target.Height()))
	put(2, lutWidth)
	put(3, lutRows)
	put(4, float32(sg.origin.X))
	put(5, float32(sg.origin.Y))
	var cur *onegpu.GraphicsPipeline
	for _, b := range sg.batches {
		p, err := r.pipeline(target.Format(), b.opaque)
		if err != nil {
			return err
		}
		if p != cur {
			cur = p
			if err := pass.SetPipeline(p); err != nil {
				return fmt.Errorf("gpu2d: %w", err)
			}
			if err := pass.SetPushConstants(0, pc[:]); err != nil {
				return fmt.Errorf("gpu2d: %w", err)
			}
			if err := pass.SetVertexBuffer(0, r.vbuf, 0, 0); err != nil {
				return fmt.Errorf("gpu2d: %w", err)
			}
		}
		g, err := r.group(b.tex, b.nearest)
		if err != nil {
			return err
		}
		if err := pass.SetBindGroup(0, g); err != nil {
			return fmt.Errorf("gpu2d: %w", err)
		}
		s := b.scissor.Sub(sg.origin)
		if err := pass.SetScissor(onegpu.ScissorRect{X: uint32(s.Min.X), Y: uint32(s.Min.Y), Width: uint32(s.Dx()), Height: uint32(s.Dy())}); err != nil {
			return fmt.Errorf("gpu2d: %w", err)
		}
		if err := pass.Draw(4, uint32(b.count), 0, uint32(b.first)); err != nil {
			return fmt.Errorf("gpu2d: %w", err)
		}
	}
	return nil
}

// mergeRects unites rectangles that overlap or touch, so the CPU rasterizer
// draws each pixel once.
func mergeRects(in []image.Rectangle) []image.Rectangle {
	out := slices.Clone(in)
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(out) && !changed; i++ {
			for j := i + 1; j < len(out); j++ {
				if out[i].Overlaps(out[j].Inset(-1)) {
					out[i] = out[i].Union(out[j])
					out = slices.Delete(out, j, j+1)
					changed = true
					break
				}
			}
		}
	}
	return out
}
