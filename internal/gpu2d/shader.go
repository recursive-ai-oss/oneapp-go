package gpu2d

import (
	_ "embed"
	"fmt"
	"sync"

	"recursiveai.org/go/oneshader"
	"recursiveai.org/go/oneshader/shader"
)

//go:embed ui.hlsl
var uiSource []byte

// shaders holds the compiled vertex and pixel entry points. They are
// compiled once per process: the compiler is deterministic and the result is
// immutable.
type shaders struct {
	vs, ps *shader.Entry
}

var (
	shadersOnce sync.Once
	shadersVal  shaders
	shadersErr  error
)

func compiledShaders() (shaders, error) {
	shadersOnce.Do(func() {
		vs, err := compileEntry("vs", oneshader.StageVertex)
		if err != nil {
			shadersErr = err
			return
		}
		ps, err := compileEntry("ps", oneshader.StagePixel)
		if err != nil {
			shadersErr = err
			return
		}
		shadersVal = shaders{vs: vs, ps: ps}
	})
	return shadersVal, shadersErr
}

// compileEntry compiles one entry point of the shader source. Each stage is
// compiled on its own: from one compilation of both, onegpu's software backend
// takes the vertex shader's outputs for color outputs of the pixel shader and
// panics, on every machine without a usable graphics card.
func compileEntry(name string, stage oneshader.Stage) (*shader.Entry, error) {
	res, err := oneshader.Compile(uiSource,
		oneshader.WithName("ui.hlsl"),
		oneshader.WithDXILPixelPosition(true),
		oneshader.WithTargets(oneshader.TargetSPIRV, oneshader.TargetIR, oneshader.TargetMSL, oneshader.TargetDXIL),
		oneshader.WithEntryPoints(oneshader.EntryRequest{Name: name, Stage: stage}))
	if err != nil {
		return nil, fmt.Errorf("gpu2d: compile shader %s: %w", name, err)
	}
	if !res.Success() {
		return nil, fmt.Errorf("gpu2d: compile shader %s: %v", name, res.Errors())
	}
	return entryOf(res, name, stage)
}

// entryOf converts one compiled entry point and its reflection into the value
// a pipeline takes.
func entryOf(res *oneshader.Result, name string, stage oneshader.Stage) (*shader.Entry, error) {
	var ep *oneshader.EntryPoint
	for i := range res.Reflection.EntryPoints {
		if res.Reflection.EntryPoints[i].Name == name {
			ep = &res.Reflection.EntryPoints[i]
		}
	}
	if ep == nil {
		return nil, fmt.Errorf("gpu2d: entry point %q missing", name)
	}
	st := shader.Pixel
	if stage == oneshader.StageVertex {
		st = shader.Vertex
	}
	e := &shader.Entry{Name: name, Stage: st, Features: shader.Features(ep.RequiredFeatures), Subgroups: shader.SubgroupOps(ep.SubgroupOperations)}
	for _, t := range []struct {
		from oneshader.Target
		to   shader.Target
	}{{oneshader.TargetSPIRV, shader.SPIRV}, {oneshader.TargetIR, shader.IR}, {oneshader.TargetDXIL, shader.DXIL}, {oneshader.TargetMSL, shader.MSL}} {
		if b, ok := res.Find(name, t.from); ok {
			e.Blobs[t.to] = b.Data
		}
	}
	if _, ok := res.Find(name, oneshader.TargetMSL); ok {
		e.MSLFunction = oneshader.MSLFunctionName(name)
	}
	if stage == oneshader.StageVertex {
		e.VertexStride = ep.VertexStride
		for _, v := range ep.Inputs {
			if v.BuiltIn == oneshader.BuiltInNone && v.Location >= 0 {
				e.Attributes = append(e.Attributes, shader.VertexAttribute{Location: uint32(v.Location), Format: shader.VertexFormat(v.Format), Offset: v.Offset})
			}
		}
	}
	for _, used := range ep.UsedResources {
		for _, r := range res.Reflection.Resources {
			if r.Name != used {
				continue
			}
			sr := shader.Resource{Name: r.Name, Kind: r.Kind, Count: r.Count, Stages: shader.StageSet(1) << st}
			for _, sl := range r.Slots {
				if sl.Target == oneshader.TargetSPIRV || sl.Target == oneshader.TargetMSL || sl.Target == oneshader.TargetDXIL {
					sr.Slots[sl.Target] = shader.Slot{Valid: true, Set: sl.Set, Binding: sl.Binding}
				}
			}
			e.Used = append(e.Used, sr)
		}
	}
	if ep.PushConstant != "" {
		for _, p := range res.Reflection.PushConstants {
			if p.Name == ep.PushConstant {
				e.Push = &shader.PushBlock{Name: p.Name, Size: p.Layout.Size, Stages: shader.StageSet(1) << st}
				// Direct3D 12 binds the block as root constants at the constant
				// buffer register the DXIL module declares, and Metal at its buffer
				// index; without the slot the root signature has no such parameter
				// and pipeline creation fails. Vulkan addresses it by offset.
				for _, sl := range p.Slots {
					if sl.Target == oneshader.TargetMSL || sl.Target == oneshader.TargetDXIL {
						e.Push.Slots[sl.Target] = shader.Slot{Valid: true, Set: sl.Set, Binding: sl.Binding}
					}
				}
			}
		}
	}
	return e, nil
}
