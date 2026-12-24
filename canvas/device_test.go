package canvas

import (
	"image"
	"slices"
	"testing"
)

// recorder is a device that notes what it is asked to do.
type recorder struct {
	device
	w, h  int
	calls []string
	clips int
}

func (r *recorder) note(s *state, op string) {
	r.calls, r.clips = append(r.calls, op), len(s.clips)
}
func (r *recorder) fill(s *state, _ *Path, _ FillRule, _ Paint)                { r.note(s, "fill") }
func (r *recorder) stroke(s *state, _ *Path, _ Matrix, _ Paint)                { r.note(s, "stroke") }
func (r *recorder) erase(s *state, _ *Path)                                    { r.note(s, "erase") }
func (r *recorder) text(s *state, t string, _, _ float64, _ []float64, _ bool) { r.note(s, "text "+t) }
func (r *recorder) measure(*state, string) TextMetrics                         { return TextMetrics{Width: 7} }
func (r *recorder) dataURL(string, float64) string                             { return "data:image/png;base64,aGk=" }
func (r *recorder) put(*image.NRGBA, image.Point)                              { r.calls = append(r.calls, "put") }
func (r *recorder) size() (int, int)                                           { return r.w, r.h }
func (r *recorder) resize(w, h int) {
	r.w, r.h = w, h
	r.calls = append(r.calls, "resize")
}

func TestDeviceGetsEveryDraw(t *testing.T) {
	r := &recorder{w: 30, h: 20}
	c := newDeviceContext(r)
	c.Save()
	c.Rect(0, 0, 5, 5)
	c.Clip(NonZero)
	c.FillRect(0, 0, 1, 1)
	if r.clips != 1 {
		t.Errorf("clips %d", r.clips)
	}
	c.Restore()
	c.StrokeRect(0, 0, 1, 1)
	if r.clips != 0 {
		t.Errorf("clips after restore %d", r.clips)
	}
	c.ClearRect(0, 0, 1, 1)
	c.FillText("hi", 0, 0)
	if err := c.DrawImage(image.NewNRGBA(image.Rect(0, 0, 2, 2)), 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.PutImageData(image.NewNRGBA(image.Rect(0, 0, 2, 2)), 1, 1); err != nil {
		t.Fatal(err)
	}
	if want := []string{"fill", "stroke", "erase", "text hi", "fill", "put"}; !slices.Equal(r.calls, want) {
		t.Errorf("calls %q", r.calls)
	}
	if u, err := c.DataURL("image/png", -1); err != nil || u != r.dataURL("", 0) || c.MeasureText("x").Width != 7 {
		t.Error("the device's answers were not used", u, err)
	}
	// The page resizes the element: the state is reset.
	c.SetLineWidth(9)
	r.w = 40
	if c.Width() != 40 || c.lineWidth != 1 {
		t.Errorf("after a resize by the page: %d, line width %v", c.Width(), c.lineWidth)
	}
	c.Resize(10, 10)
	if r.w != 10 || c.Height() != 10 {
		t.Error("Resize did not reach the element")
	}
}
