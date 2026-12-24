package oneapp_test

import (
	"context"
	"os"
	"testing"
	"time"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneapp/oneapptest"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

type hello struct{ oneui.Base }

func (h *hello) Build(parent, before changeset.NodeID) {
	c := h.Context()
	c.AddStyleSheet("t", "body{margin:0;background:#fff} button{margin:20px;padding:8px 16px;background:#18181b;color:#fff;border-radius:6px;border:0;font:14px sans-serif}")
	b := c.CreateElement("button")
	c.Insert(b, c.CreateText("Hello"), 0)
	c.Insert(parent, b, before)
	h.Adopt(b)
}
func (h *hello) Update(uint64) {}

func TestHeadlessRunAndCapture(t *testing.T) {
	app, err := oneapp.New(oneapp.WithHeadless(true), oneapp.WithID("org.example.t"), oneapp.WithSize(320, 200),
		oneapp.WithRoot(func() oneui.Component { return &hello{} }))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	go func() {
		time.Sleep(300 * time.Millisecond)
		app.Post(func() {
			img, _ := app.Main().Capture(oneapp.CaptureWindow)
			if img == nil {
				t.Error("no frame")
			} else if dir := os.Getenv("CAPTURE_DIR"); dir != "" {
				f, _ := os.Create(dir + "/hello.png")
				defer f.Close()
				pngEncode(f, img)
			}
			t.Log("frames", oneapptest.Frames(app.Main()))
			app.Quit()
		})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
