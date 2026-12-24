package oneapp

import (
	"errors"
	"testing"

	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneapp/kit"
	"recursiveai.org/go/oneui"
)

func TestHostOfAWindow(t *testing.T) {
	c := &kit.Card{}
	app, _, step := stepped(t, WithRoot(func() oneui.Component { return c }))
	h := host.Of(c.Context())
	var got []string
	var failed []error
	h.WriteClipboard("copied", func(err error) { failed = append(failed, err) })
	h.ReadClipboard(func(s string, err error) { got, failed = append(got, s), append(failed, err) })
	h.OpenURL("https://example.org/", func(err error) { failed = append(failed, err) })
	h.Notify(host.Notification{Title: "Saved"}, func(err error) { failed = append(failed, err) })
	var camera error
	h.Capture(host.CaptureOptions{}, func(_ host.File, err error) { camera = err })
	if err := h.OpenWindow(host.Window{Title: "Second", Root: func() oneui.Component { return &kit.Card{} }}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && (len(failed) < 4 || camera == nil); i++ {
		step()
	}
	if len(failed) != 4 || errors.Join(failed...) != nil || len(got) != 1 || got[0] != "copied" {
		t.Errorf("answers %d %v, clipboard %q", len(failed), errors.Join(failed...), got)
	}
	if !errors.Is(camera, errors.ErrUnsupported) {
		t.Errorf("camera: %v", camera)
	}
	if urls := app.openedURLs(); len(urls) != 1 || app.OpenWindows() != 2 {
		t.Errorf("opened %v, %d windows", urls, app.OpenWindows())
	}
}
