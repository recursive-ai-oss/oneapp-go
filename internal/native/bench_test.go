package native_test

import (
	"context"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
)

func newCounterDoc(tb testing.TB) (*native.Document, *oneui.Context, *counter) {
	d, err := native.New(native.Options{Page: onerender.Options{Width: 960, Height: 720, DevicePixelRatio: 1}})
	if err != nil {
		tb.Fatal(err)
	}
	ctx := oneui.New(d, oneui.WithErrorHandler(func(e error) { tb.Error(e) }))
	c := &counter{}
	if err := ctx.Mount(c); err != nil {
		tb.Fatal(err)
	}
	return d, ctx, c
}

// BenchmarkFirstFrame measures a page from nothing to its first pixels:
// document, mount, layout, display list and the CPU raster.
func BenchmarkFirstFrame(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		d, _, _ := newCounterDoc(b)
		f, err := d.Paint()
		if err != nil || !f.Full {
			b.Fatal(err, f.Full)
		}
		p := present.NewCPU(present.CPUOptions{Images: d.Page()})
		if err := p.Present(context.Background(), f, 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkDamageFrame measures one state change to the repainted region: the
// change set, the page update, layout, the display list diff and the raster of
// the damage only.
func BenchmarkDamageFrame(b *testing.B) {
	d, ctx, c := newCounterDoc(b)
	p := present.NewCPU(present.CPUOptions{Images: d.Page()})
	f, _ := d.Paint()
	if err := p.Present(context.Background(), f, 1); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		c.n = (c.n + 1) % 10
		c.Invalidate(1)
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
		f, err := d.Paint()
		if err != nil || f.Empty || f.Full {
			b.Fatal(err, f.Empty, f.Full)
		}
		if err := p.Present(context.Background(), f, 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkApplyChangeSet measures a component's state change from the
// context's commit to the page being up to date, with no drawing.
func BenchmarkApplyChangeSet(b *testing.B) {
	_, ctx, c := newCounterDoc(b)
	b.ReportAllocs()
	for b.Loop() {
		c.n = (c.n + 1) % 10
		c.Invalidate(1)
		if err := ctx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
}
