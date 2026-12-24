package oneapp

import (
	"errors"
	"fmt"
	"time"

	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneplatform/location"
	"recursiveai.org/go/oneplatform/share"
	"recursiveai.org/go/oneplatform/shell"
)

// windowHost is what a window's components reach through [host.Of].
type windowHost struct{ w *Window }

func (h windowHost) OpenURL(address string, done func(error)) { h.w.app.OpenURL(address, done) }

func (h windowHost) Notify(n host.Notification, done func(error)) {
	h.w.app.Notify(Notification{ID: n.ID, Title: n.Title, Body: n.Body, OnClick: n.OnClick}, done)
}

func (h windowHost) Share(r share.Request, done func(share.Status, error)) { h.w.app.Share(r, done) }

func (h windowHost) ReadClipboard(done func(string, error)) {
	h.w.app.Post(func() {
		if done != nil {
			done(h.w.app.plat.Clipboard().Text())
		}
	})
}

func (h windowHost) WriteClipboard(text string, done func(error)) {
	h.w.app.Post(func() {
		var err error
		if e := h.w.app.plat.Clipboard().SetText(text); e != nil {
			err = fmt.Errorf("host: the clipboard did not take the text: %w", e)
		}
		if done != nil {
			done(err)
		}
	})
}

func (h windowHost) Locate(o location.Options, maxAge time.Duration, done func(location.Position, error)) {
	h.w.app.Locate(o, maxAge, done)
}

// Capture answers that there is no camera application to ask.
func (h windowHost) Capture(o host.CaptureOptions, done func(host.File, error)) {
	h.w.app.Capture(o, done)
}

func (h windowHost) ConfirmPresence(reason string, done func(error)) {
	h.w.app.ConfirmPresence(reason, done)
}

func (h windowHost) Print(done func(error)) {
	h.w.Print(func(_ PrintResult, err error) {
		if errors.Is(err, shell.ErrCanceled) {
			err = fmt.Errorf("%w: %w", host.ErrCanceled, err)
		}
		if done != nil {
			done(err)
		}
	})
}

func (h windowHost) OpenWindow(w host.Window) error {
	opts := []WindowOption{WithSize(w.Width, w.Height), WithRoot(w.Root)}
	if w.Title != "" {
		opts = append(opts, WithTitle(w.Title))
	}
	_, err := h.w.app.NewWindow(opts...)
	return err
}
