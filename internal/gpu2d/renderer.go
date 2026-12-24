// Package gpu2d draws an onerender display list with onegpu.
//
// A [Renderer] keeps one frame texture. Draw redraws a region of it from a
// list: shapes, gradients, simple borders and images go through one instanced
// shader; glyph runs, SVG, paths, shadows and dashed borders are rasterized
// once by onerender's CPU rasterizer into an atlas and drawn as textured
// quads; the scopes the shader cannot reproduce (filters, masks, blend groups,
// rounded and path clips, 3D) are patched in from the CPU rasterizer after the
// native items, by region. Everything the renderer draws equals what the
// rasterizer draws within anti-aliasing noise on edges that do not fall on the
// pixel grid.
package gpu2d

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"recursiveai.org/go/onegpu"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
)

const (
	atlasSize  = 2048
	lutWidth   = 2048
	lutRows    = 256
	maxInst    = 1 << 20
	minInstCap = 4096
)

// Options configure a Renderer.
type Options struct {
	// DevicePixelRatio is device pixels per CSS px; zero means 1.
	DevicePixelRatio float64
	// Background clears the frame; the zero value is opaque white. Only the
	// opaque part of the colour is used: the frame is always opaque.
	Background color.NRGBA
	// Images supplies the pixels behind image items.
	Images raster.PixelSource
	// AtlasSize is the side in pixels of the atlas that holds rasterized
	// glyph runs, shadows and the like; zero means 2048. When a frame needs
	// more, the atlas is cleared and the frame drawn again.
	AtlasSize int
}

// Stats counts the work of the last Draw.
type Stats struct {
	Instances int // quads drawn natively
	Batches   int // draw calls
	Passes    int // render passes (one more per layer, two with a layer in the middle)
	Restarts  int // times a full atlas or gradient table made the frame start over
	Patched   int // regions the CPU rasterizer drew
	Leaves    int // items rasterized into the atlas this frame
	Uploads   int // texture writes this frame
}

// Renderer draws display lists into a texture of one device.
type Renderer struct {
	dev *onegpu.Device
	opt Options

	w, h      int
	frame     *onegpu.Texture // the finished picture, RGBA8
	patch     *onegpu.Texture // pixels the CPU rasterizer drew
	atlas     *atlas
	layerPool []*layerTex
	lut       *lut

	vs, ps *onegpu.ShaderModule
	layout *onegpu.PipelineLayout
	pipes  map[pipeKey]*onegpu.GraphicsPipeline
	linear *onegpu.Sampler
	pixel  *onegpu.Sampler
	lutSmp *onegpu.Sampler
	groups map[groupKey]*onegpu.BindGroup

	vbuf    *onegpu.Buffer
	vbufCap int
	scratch []byte

	images map[onerender.ImageHandle]*imageTex

	cpu *image.NRGBA // scratch surface of the patches

	stats Stats
}

type pipeKey struct {
	format onegpu.Format
	opaque bool
}

type groupKey struct {
	tex     *onegpu.Texture
	nearest bool
}

// New makes a renderer for frames of w by h device pixels on dev.
func New(dev *onegpu.Device, w, h int, o Options) (*Renderer, error) {
	if dev == nil {
		return nil, errors.New("gpu2d: nil device")
	}
	if o.DevicePixelRatio <= 0 || math.IsNaN(o.DevicePixelRatio) {
		o.DevicePixelRatio = 1
	}
	if o.Background == (color.NRGBA{}) {
		o.Background = color.NRGBA{255, 255, 255, 255}
	}
	o.Background.A = 255
	r := &Renderer{dev: dev, opt: o, pipes: map[pipeKey]*onegpu.GraphicsPipeline{}, groups: map[groupKey]*onegpu.BindGroup{}, images: map[onerender.ImageHandle]*imageTex{}}
	sh, err := compiledShaders()
	if err != nil {
		return nil, err
	}
	max := int(dev.Capabilities().MaxTextureSize)
	if max == 0 {
		max = 4096
	}
	if w < 1 || h < 1 || w > max || h > max {
		return nil, fmt.Errorf("gpu2d: frame size %dx%d outside 1..%d", w, h, max)
	}
	if r.vs, err = dev.NewShaderModule(sh.vs); err != nil {
		return nil, fmt.Errorf("gpu2d: %w", err)
	}
	if r.ps, err = dev.NewShaderModule(sh.ps); err != nil {
		return nil, fmt.Errorf("gpu2d: %w", err)
	}
	if r.linear, err = dev.NewSampler(onegpu.LinearSampler()); err != nil {
		return nil, fmt.Errorf("gpu2d: %w", err)
	}
	if r.pixel, err = dev.NewSampler(onegpu.NearestSampler()); err != nil {
		return nil, fmt.Errorf("gpu2d: %w", err)
	}
	if r.lutSmp, err = dev.NewSampler(onegpu.LinearSampler()); err != nil {
		return nil, fmt.Errorf("gpu2d: %w", err)
	}
	// The first pipeline fixes the layout every other pipeline and bind group shares.
	if _, err := r.pipeline(onegpu.FormatRgba8Unorm, false); err != nil {
		return nil, err
	}
	if r.atlas, err = newAtlas(dev, o.AtlasSize); err != nil {
		return nil, err
	}
	if r.lut, err = newLUT(dev); err != nil {
		return nil, err
	}
	if err := r.Resize(w, h); err != nil {
		return nil, err
	}
	return r, nil
}

// Close releases every GPU object of the renderer.
func (r *Renderer) Close() {
	for _, g := range r.groups {
		g.Close()
	}
	for _, p := range r.pipes {
		p.Close()
	}
	for _, t := range r.images {
		t.tex.Close()
	}
	for _, c := range []interface{ Close() error }{r.frame, r.patch, r.vbuf, r.vs, r.ps, r.linear, r.pixel, r.lutSmp, r.layout} {
		if isNil(c) {
			continue
		}
		c.Close()
	}
	for _, l := range r.layerPool {
		if l != nil {
			l.tex.Close()
		}
	}
	if r.atlas != nil {
		r.atlas.tex.Close()
	}
	if r.lut != nil {
		r.lut.tex.Close()
	}
}

func isNil(c interface{ Close() error }) bool {
	switch v := c.(type) {
	case *onegpu.Texture:
		return v == nil
	case *onegpu.Buffer:
		return v == nil
	case *onegpu.ShaderModule:
		return v == nil
	case *onegpu.Sampler:
		return v == nil
	case *onegpu.PipelineLayout:
		return v == nil
	}
	return c == nil
}

// Stats returns the counters of the last Draw.
func (r *Renderer) Stats() Stats { return r.stats }

// Size returns the frame size in device pixels.
func (r *Renderer) Size() (w, h int) { return r.w, r.h }

// Frame returns the frame texture: RGBA8, sampled, copyable.
func (r *Renderer) Frame() *onegpu.Texture { return r.frame }

// Resize changes the frame size; the next Draw must cover the whole frame.
func (r *Renderer) Resize(w, h int) error {
	if w < 1 || h < 1 {
		return fmt.Errorf("gpu2d: frame size %dx%d", w, h)
	}
	if r.frame != nil && w == r.w && h == r.h {
		return nil
	}
	usage := onegpu.TextureRenderTarget | onegpu.TextureSampled | onegpu.TextureCopySrc | onegpu.TextureCopyDst
	f, err := r.dev.NewTexture(onegpu.Texture2D(uint32(w), uint32(h), onegpu.FormatRgba8Unorm, usage))
	if err != nil {
		return fmt.Errorf("gpu2d: frame: %w", err)
	}
	p, err := r.dev.NewTexture(onegpu.Texture2D(uint32(w), uint32(h), onegpu.FormatRgba8Unorm, onegpu.TextureSampled|onegpu.TextureCopyDst))
	if err != nil {
		f.Close()
		return fmt.Errorf("gpu2d: patch: %w", err)
	}
	if r.frame != nil {
		r.frame.Close()
		r.patch.Close()
		for k, g := range r.groups {
			g.Close()
			delete(r.groups, k)
		}
	}
	r.frame, r.patch = f, p
	r.w, r.h = w, h
	r.cpu = nil
	return nil
}

// InvalidateImage drops the texture of an image whose pixels changed.
func (r *Renderer) InvalidateImage(h onerender.ImageHandle) {
	if t, ok := r.images[h]; ok {
		r.dropGroups(t.tex)
		t.tex.Close()
		delete(r.images, h)
	}
}

func (r *Renderer) dropGroups(t *onegpu.Texture) {
	for k, g := range r.groups {
		if k.tex == t {
			g.Close()
			delete(r.groups, k)
		}
	}
}

// pipeline returns the pipeline for a target format, with blending (opaque
// false: premultiplied source over) or without (opaque true: copy).
func (r *Renderer) pipeline(f onegpu.Format, opaque bool) (*onegpu.GraphicsPipeline, error) {
	k := pipeKey{f, opaque}
	if p, ok := r.pipes[k]; ok {
		return p, nil
	}
	sh, _ := compiledShaders()
	vl, err := onegpu.VertexLayoutOf(sh.vs, onegpu.WithStepMode(onegpu.StepModeInstance))
	if err != nil {
		return nil, fmt.Errorf("gpu2d: vertex layout: %w", err)
	}
	target := onegpu.ColorTarget{Format: f}
	if !opaque {
		target.Blend = onegpu.BlendPremultiplied()
	}
	opts := []onegpu.PipelineOption{onegpu.WithVertexBuffers(vl), onegpu.WithTopology(onegpu.PrimitiveTriangleStrip), onegpu.WithPipelineLabel("gpu2d")}
	if r.layout != nil {
		opts = append(opts, onegpu.WithPipelineLayout(r.layout))
	}
	p, err := r.dev.NewRenderPipeline(sh.vs, sh.ps, []onegpu.ColorTarget{target}, opts...)
	if err != nil {
		return nil, fmt.Errorf("gpu2d: pipeline: %w", err)
	}
	if r.layout == nil {
		r.layout = p.Layout()
	}
	r.pipes[k] = p
	return p, nil
}

// group returns the bind group that shows tex (the atlas when nil) with the
// gradient table.
func (r *Renderer) group(tex *onegpu.Texture, nearest bool) (*onegpu.BindGroup, error) {
	if tex == nil {
		tex = r.atlas.tex
	}
	k := groupKey{tex, nearest}
	if g, ok := r.groups[k]; ok {
		return g, nil
	}
	s := r.linear
	if nearest {
		s = r.pixel
	}
	g, err := r.dev.NewBindGroup(r.layout, 0,
		onegpu.TextureEntry(0, tex), onegpu.SamplerEntry(1, s),
		onegpu.TextureEntry(2, r.lut.tex), onegpu.SamplerEntry(3, r.lutSmp))
	if err != nil {
		return nil, fmt.Errorf("gpu2d: bind group: %w", err)
	}
	r.groups[k] = g
	return g, nil
}

func (r *Renderer) ensureVBuf(n int) error {
	need := n * instanceBytes
	if r.vbuf != nil && r.vbufCap >= need {
		return nil
	}
	c := r.vbufCap
	if c < minInstCap*instanceBytes {
		c = minInstCap * instanceBytes
	}
	for c < need {
		c *= 2
	}
	b, err := r.dev.NewBuffer(onegpu.BufferDesc{Size: uint64(c), Usage: onegpu.BufferVertex | onegpu.BufferCopyDst})
	if err != nil {
		return fmt.Errorf("gpu2d: instance buffer: %w", err)
	}
	if r.vbuf != nil {
		r.vbuf.Close()
	}
	r.vbuf, r.vbufCap = b, c
	return nil
}

// Read copies the frame to an image (opaque pixels, rows from the top).
func (r *Renderer) Read(ctx context.Context) (*image.NRGBA, error) {
	img, err := r.dev.ReadTextureRGBA(ctx, r.frame, r.frame.Level(0, 0))
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(img.Bounds())
	copy(out.Pix, img.Pix) // opaque: premultiplied and straight agree
	return out, nil
}

// SetDevicePixelRatio changes the scale of later draws; the next Draw must
// cover the whole frame.
func (r *Renderer) SetDevicePixelRatio(dpr float64) {
	if dpr <= 0 || math.IsNaN(dpr) {
		dpr = 1
	}
	r.opt.DevicePixelRatio = dpr
}

// ReadRegion copies a region of the frame into dst as RGBA8, rows from the
// top, tightly packed; dst must hold region.Dx()*region.Dy()*4 bytes.
func (r *Renderer) ReadRegion(ctx context.Context, region image.Rectangle, dst []byte) error {
	region = region.Intersect(image.Rect(0, 0, r.w, r.h))
	if region.Empty() {
		return nil
	}
	reg := onegpu.TextureRegion{X: uint32(region.Min.X), Y: uint32(region.Min.Y), Width: uint32(region.Dx()), Height: uint32(region.Dy()), Depth: 1}
	if len(dst) < region.Dx()*region.Dy()*4 {
		return fmt.Errorf("gpu2d: buffer of %d bytes for %d pixels", len(dst), region.Dx()*region.Dy())
	}
	return r.dev.ReadTexture(ctx, r.frame, reg, dst[:region.Dx()*region.Dy()*4])
}
