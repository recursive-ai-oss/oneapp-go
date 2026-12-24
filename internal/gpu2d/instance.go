package gpu2d

import (
	"encoding/binary"
	"image"
	"math"

	"recursiveai.org/go/onegpu"
)

// Instance kinds; they match the constants of ui.hlsl.
const (
	kindFill    = 0
	kindRing    = 1
	kindImage   = 2
	kindTiled   = 3
	kindReplace = 4
	kindClear   = 5
)

// instanceBytes is the size of one instance in the vertex buffer: fourteen
// float4 attributes.
const instanceBytes = 14 * 16

// instance is one quad of the frame. The field order is the attribute order of
// the vertex stage.
type instance struct {
	quad, rect, m0, m1, rx, ry, color, p0, p1, p2, p3, cr, crx, cry [4]float32
}

func (in *instance) put(b []byte) {
	i := 0
	for _, v := range [...]*[4]float32{&in.quad, &in.rect, &in.m0, &in.m1, &in.rx, &in.ry, &in.color, &in.p0, &in.p1, &in.p2, &in.p3, &in.cr, &in.crx, &in.cry} {
		for _, f := range v {
			binary.LittleEndian.PutUint32(b[i:], math.Float32bits(f))
			i += 4
		}
	}
}

// batch is a run of instances drawn with one scissor, one texture and one
// pipeline.
type batch struct {
	scissor image.Rectangle
	tex     *onegpu.Texture // nil: the atlas stands in
	nearest bool
	opaque  bool // copy pipeline: no blending
	first   int
	count   int
}

func f4(a, b, c, d float64) [4]float32 {
	return [4]float32{float32(a), float32(b), float32(c), float32(d)}
}
