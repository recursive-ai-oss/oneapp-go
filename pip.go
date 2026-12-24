package oneapp

import (
	"errors"
	"fmt"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// ErrPictureInPicture is returned (wrapped, with the reason) by
// [Window.RequestPictureInPicture] where the video cannot float.
var ErrPictureInPicture = errors.New("oneapp: picture-in-picture is not available")

// The small window shows one video element whose resource is the floating
// player's: there is one decoder, and its pictures go to both.
const (
	pipAddress = "oneapp-pip:"
	pipHTML    = `<!DOCTYPE html><html><head><style>html,body{margin:0;height:100%;background:#000}` +
		`video{display:block;width:100%;height:100%;object-fit:contain}</style></head><body><video src="` + pipAddress + `"></video></body></html>`
	pipWidth = 320
)

// pipState is the one video an app floats.
type pipState struct {
	source *mediaPlayer
	window *Window
	mirror *mirrorPlayer
}

// mirrorPlayer is the small window's player. It controls nothing: the
// element that floats keeps playing, pausing and seeking its own.
type mirrorPlayer struct {
	sink   *onerender.MediaSink
	window *Window
	closed bool
}

func (m *mirrorPlayer) Play()                   {}
func (m *mirrorPlayer) Pause()                  {}
func (m *mirrorPlayer) Seek(float64)            {}
func (m *mirrorPlayer) SetVolume(float64)       {}
func (m *mirrorPlayer) SetMuted(bool)           {}
func (m *mirrorPlayer) SetPlaybackRate(float64) {}
func (m *mirrorPlayer) Close()                  { m.closed = true }

func (m *mirrorPlayer) emit(fn func()) {
	if m.closed || m.window == nil || m.window.closed {
		return
	}
	if err := m.window.doc.Guard(fn); err != nil {
		m.window.errs = append(m.window.errs, err)
	}
	m.window.doc.MarkDirty()
}

// mirror opens the small window's resource.
func (a *App) mirror(req onerender.MediaRequest) (onerender.MediaPlayer, error) {
	if a.pip == nil || a.pip.mirror != nil {
		return nil, ErrPictureInPicture
	}
	m := &mirrorPlayer{sink: req.Sink}
	a.pip.mirror = m
	return m, nil
}

func (m *mirrorPlayer) show(src *mediaPlayer) {
	if src.last != nil {
		m.emit(func() { m.sink.FrameReady(onerender.MediaFrame{Image: src.last}) })
	}
}

func (a *App) pictureChanged(p *mediaPlayer) {
	if a.pip != nil && a.pip.source == p && a.pip.mirror != nil {
		a.pip.mirror.show(p)
	}
}

func (a *App) pictureGone(p *mediaPlayer) {
	if a.pip != nil && a.pip.source == p {
		a.closePictureInPicture()
	}
}

// SetPictureInPicture implements onerender.MediaPictureInPictureHost, for the
// element's methods and the entry in its controls' menu.
func (h *mediaHost) SetPictureInPicture(element onerender.NodeID, enter bool) {
	a, p := h.w.app, h.players[element]
	switch {
	case p == nil:
	case !enter:
		if a.pip != nil && a.pip.source == p {
			a.closePictureInPicture()
		}
	case a.pip != nil && a.pip.source == p, !p.loaded, !p.video, !h.w.canFloat():
	default:
		a.closePictureInPicture() // one video floats at a time
		if err := a.float(p); err != nil {
			h.w.errs = append(h.w.errs, err)
		}
	}
}

// canFloat reports whether a small window can be kept above the others. A
// headless app has no stacking and floats one all the same, so that what a
// program does with it can be run without a desktop.
func (w *Window) canFloat() bool { return w.app.cfg.Headless || w.plat.CanKeepAbove() }

// MediaMenuFeatures implements onerender.MediaMenuHost.
func (h *mediaHost) MediaMenuFeatures() onerender.MediaMenuFeatures {
	f := onerender.MediaMenuPlaybackRate
	if h.w.canFloat() {
		f |= onerender.MediaMenuPictureInPicture
	}
	return f
}

func (a *App) float(p *mediaPlayer) error {
	state := &pipState{source: p}
	a.pip = state
	height := pipWidth * 9 / 16
	if p.width > 0 && p.height > 0 {
		height = min(max(pipWidth*p.height/p.width, 90), 640)
	}
	w, err := a.NewWindow(WithTitle("Picture in picture"), WithSize(pipWidth, height), WithHTML(pipHTML),
		WithMainWindow(false), WithKeepAbove(true),
		WithOnClosed(func(*Window) {
			if a.pip == state {
				a.closePictureInPicture()
			}
		}))
	if err != nil {
		a.pip = nil
		return fmt.Errorf("%w: %v", ErrPictureInPicture, err)
	}
	state.window = w
	w.floating = a.cfg.Headless
	// A click plays or pauses the element that floats.
	w.doc.Page().AddEventListener(onerender.NodeDocument, "click", func(*onerender.Event) {
		a.sched.Schedule(0, func() {
			if p.closed {
				return
			}
			p.emit(func() {
				if el := p.h.w.doc.Page().MediaElement(p.req.Element); el != nil {
					if el.Paused() {
						_ = el.Play() // a failure shows as the element's error event
					} else {
						el.Pause()
					}
				}
			})
		})
	}, onerender.ListenerOptions{})
	if m := state.mirror; m != nil {
		m.window = w
		a.sched.Schedule(0, func() {
			m.emit(func() {
				m.sink.MetadataLoaded(p.duration, p.width, p.height)
				m.sink.ReadyStateChanged(onerender.MediaHaveEnoughData)
			})
			m.show(p)
		})
	}
	p.floating(true)
	return nil
}

// floating tells the element whether it floats, and fires
// enterpictureinpicture or leavepictureinpicture, which bubble
// (Picture-in-Picture); the engine leaves the events to its host.
func (p *mediaPlayer) floating(on bool) {
	typ := "leavepictureinpicture"
	if on {
		typ = "enterpictureinpicture"
	}
	p.emit(func() {
		p.req.Sink.PictureInPictureChanged(on)
		p.h.w.doc.Page().DispatchEvent(p.req.Element, &onerender.Event{Type: typ, Bubbles: true, Trusted: true})
	})
}

func (a *App) closePictureInPicture() bool {
	s := a.pip
	if s == nil {
		return false
	}
	a.pip = nil
	if s.window != nil {
		s.window.Close()
	}
	s.source.floating(false)
	return true
}

// ExitPictureInPicture closes the small window of a floating video and
// reports whether there was one. Call it on the UI goroutine.
func (a *App) ExitPictureInPicture() bool { return a.closePictureInPicture() }

// PictureInPictureWindow returns the small window a video floats in, or nil.
// Call it on the UI goroutine.
func (a *App) PictureInPictureWindow() *Window {
	if a.pip == nil {
		return nil
	}
	return a.pip.window
}

// PictureInPictureElement returns this window's video element that floats, or
// 0 when none does. Call it on the UI goroutine.
func (w *Window) PictureInPictureElement() changeset.NodeID {
	s := w.app.pip
	if s == nil || s.source.h.w != w {
		return 0
	}
	return w.doc.NodeOf(s.source.req.Element)
}

// RequestPictureInPicture floats a video element, as the element's
// requestPictureInPicture() does (Picture-in-Picture). It fails with
// [ErrPictureInPicture] for anything but a video whose metadata has loaded, for
// one that disables it, and where the window system cannot keep a window above
// others. Call it on the UI goroutine.
func (w *Window) RequestPictureInPicture(n changeset.NodeID) error {
	if w.closed {
		return ErrClosed
	}
	if w.doc.PageID(n) == onerender.NoNode || !w.doc.ControlMedia(n, changeset.MediaCommand{Op: changeset.MediaRequestPictureInPicture}) {
		return ErrPictureInPicture
	}
	return nil
}
