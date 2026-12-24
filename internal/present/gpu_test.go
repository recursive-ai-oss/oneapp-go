package present_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts"
)

// target records the frames a presenter shows.
type target struct {
	w, h   int
	pixels []byte // the window's buffer as of the last frame
	frames int
	last   oneplatform.Frame
}

func (t *target) PixelSize() (int, int) { return t.w, t.h }
func (t *target) Present(f oneplatform.Frame) error {
	t.frames++
	t.last = f
	t.pixels = append(t.pixels[:0], f.Pix...)
	return nil
}

func paint(t testing.TB, html string, w, h int) *onerender.DisplayList {
	t.Helper()
	doc, err := onehtml.ParseBytes([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: float64(w), Height: float64(h), Fonts: onerender.NewRegisteredFonts()})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	p.Layout()
	l := onerender.NewDisplayList()
	if err := p.Paint(l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	return l
}

const pageA = `<style>html{background:#fff}body{margin:0;font-family:sans-serif}.a{position:absolute;left:10px;top:10px;width:100px;height:60px;background:#e11d48;border-radius:12px}
.b{position:absolute;left:130px;top:20px;width:80px;height:80px;background:linear-gradient(#2563eb,#16a34a)}</style><div class=a></div><div class=b></div><p style="position:absolute;left:12px;top:100px">Hello GPU</p>`

func countBad(a, b []byte, tol int) (bad int) {
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		if d > tol {
			bad++
		}
	}
	return
}

func TestGPUMatchesCPU(t *testing.T) {
	l := paint(t, pageA, 240, 160)
	frame := native.Frame{List: l, Damage: image.Rect(0, 0, 240, 160), Full: true}

	cpuT := &target{w: 240, h: 160}
	cpu := present.NewCPU(present.CPUOptions{Target: cpuT, Background: color.White})
	if err := cpu.Present(context.Background(), frame, 1); err != nil {
		t.Fatal(err)
	}
	gpuT := &target{w: 240, h: 160}
	g := present.New(present.Options{CPUOptions: present.CPUOptions{Target: gpuT, Background: color.White}, GPU: true})
	defer g.Close()
	if st := present.StatusOf(g); st.Kind != present.GPU {
		t.Skipf("no GPU device: %+v", st)
	}
	if err := g.Present(context.Background(), frame, 1); err != nil {
		t.Fatal(err)
	}
	if bad := countBad(cpuT.pixels, gpuT.pixels, 24); bad > len(cpuT.pixels)/500 {
		t.Fatalf("GPU frame differs from the CPU frame in %d samples of %d", bad, len(cpuT.pixels))
	}
	if gpuT.last.Damage != nil {
		t.Errorf("a full frame carries damage: %v", gpuT.last.Damage)
	}

	// Nothing changed: no frame.
	n := gpuT.frames
	if err := g.Present(context.Background(), native.Frame{List: l, Empty: true}, 1); err != nil {
		t.Fatal(err)
	}
	if gpuT.frames != n {
		t.Errorf("an empty frame was presented")
	}

	// A damaged frame touches only its region, and the window's buffer stays whole.
	before := append([]byte(nil), gpuT.pixels...)
	d := image.Rect(10, 10, 60, 40)
	if err := g.Present(context.Background(), native.Frame{List: l, Damage: d}, 1); err != nil {
		t.Fatal(err)
	}
	if len(gpuT.last.Damage) != 1 || gpuT.last.Damage[0].Width != 50 || gpuT.last.Damage[0].Height != 30 {
		t.Errorf("damage = %v", gpuT.last.Damage)
	}
	if !bytes.Equal(before, gpuT.pixels) {
		t.Errorf("redrawing an unchanged region changed the window's buffer")
	}
	if img := g.Image(); img == nil || img.Rect.Dx() != 240 {
		t.Errorf("Image = %v", img)
	}
}

func TestLossFallsBackToCPU(t *testing.T) {
	l := paint(t, pageA, 240, 160)
	frame := native.Frame{List: l, Damage: image.Rect(0, 0, 240, 160), Full: true}
	tg := &target{w: 240, h: 160}
	g := present.New(present.Options{CPUOptions: present.CPUOptions{Target: tg}, GPU: true})
	defer g.Close()
	if present.StatusOf(g).Kind != present.GPU {
		t.Skip("no GPU device")
	}
	if err := g.Present(context.Background(), frame, 1); err != nil {
		t.Fatal(err)
	}
	// A second window shares the device.
	tg2 := &target{w: 240, h: 160}
	g2 := present.New(present.Options{CPUOptions: present.CPUOptions{Target: tg2}, GPU: true})
	defer g2.Close()

	before, after, err := present.SimulateLoss(g)
	if err != nil {
		t.Fatal(err)
	}
	if before.Kind != present.GPU || after.Kind != present.CPU || after.Reason != present.ReasonGPUFailed {
		t.Fatalf("before %+v, after %+v", before, after)
	}
	// The window keeps drawing, whole, on the CPU.
	n := tg.frames
	if err := g.Present(context.Background(), native.Frame{List: l, Damage: image.Rect(0, 0, 10, 10)}, 1); err != nil {
		t.Fatal(err)
	}
	if tg.frames != n+1 || tg.last.Damage != nil {
		t.Errorf("after the switch: frames %d (want %d), damage %v", tg.frames, n+1, tg.last.Damage)
	}
	// The device is shared: the other window falls back as it next draws.
	if err := g2.Present(context.Background(), native.Frame{List: l, Damage: image.Rect(0, 0, 10, 10)}, 1); err != nil {
		t.Fatal(err)
	}
	if st := present.StatusOf(g2); st.Kind != present.CPU || st.Reason != present.ReasonGPUFailed {
		t.Errorf("second window: %+v", st)
	}
	if _, _, err := present.SimulateLoss(g); err != present.ErrUnavailable {
		t.Errorf("a window on the CPU: %v", err)
	}
}

func TestNoDevice(t *testing.T) {
	t.Setenv("ONEGPU_BACKEND", "cpu") // the software backend of onegpu does not count as a device
	tg := &target{w: 64, h: 64}
	g := present.New(present.Options{CPUOptions: present.CPUOptions{Target: tg}, GPU: true})
	defer g.Close()
	if st := present.StatusOf(g); st.Kind != present.CPU || st.Reason != present.ReasonNoGPUDevice {
		t.Fatalf("status %+v", st)
	}
	l := paint(t, pageA, 64, 64)
	if err := g.Present(context.Background(), native.Frame{List: l, Damage: image.Rect(0, 0, 64, 64), Full: true}, 1); err != nil {
		t.Fatal(err)
	}
	if tg.frames != 1 {
		t.Errorf("frames %d", tg.frames)
	}
	if _, _, err := present.SimulateLoss(g); err != present.ErrUnavailable {
		t.Errorf("SimulateLoss on the CPU: %v", err)
	}
}

func TestRequestedAndEnvironment(t *testing.T) {
	for _, r := range []present.Reason{present.ReasonRequested, present.ReasonEnvironment} {
		g := present.New(present.Options{CPUOptions: present.CPUOptions{Target: &target{w: 8, h: 8}}, CPUReason: r})
		if st := present.StatusOf(g); st.Kind != present.CPU || st.Reason != r {
			t.Errorf("%s: %+v", r, st)
		}
		g.Close()
	}
}
