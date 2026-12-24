package oneapp

import (
	"math"

	"recursiveai.org/go/oneui/changeset"
	"recursiveai.org/go/oneui/dom"
)

// mediaVerb lists the page's audio and video elements, or reads and drives one.
func mediaVerb() *verb {
	return &verb{name: "media", windowed: true, doc: "Lists audio and video elements, or reads and drives one.",
		args: []argSpec{{"selector", kString, "CSS selector"}, {"index", kInt, "the nth match (default 0)"},
			{"play", kBool, "play (true) or pause"}, {"seek", kNum, "seconds"}, {"volume", kNum, "0 to 1"}, {"muted", kBool, ""},
			{"rate", kNum, "playback rate"}, {"loop", kBool, ""}, {"pip", kBool, "float the video, or bring it back"}},
		run: func(c *call) (any, error) {
			w := c.win
			sel, err := c.str("selector", "")
			if err != nil {
				return nil, err
			}
			var nodes []*dom.Node
			if sel == "" {
				if nodes, err = w.doc.Ref().QueryAll("audio,video"); err != nil {
					return nil, err
				}
			} else {
				idx, err := c.intv("index", 0)
				if err != nil {
					return nil, err
				}
				n, err := w.find(sel, idx)
				if err != nil {
					return nil, err
				}
				if _, ok := w.doc.MediaState(n.ID()); !ok {
					return nil, vErr(codeInvalid, "%q is not an audio or video element", sel)
				}
				if err := c.driveMedia(n.ID()); err != nil {
					return nil, err
				}
				c.app.settle()
				nodes = []*dom.Node{n}
			}
			list := []any{}
			for _, n := range nodes {
				if m := w.describeMedia(n, sel); m != nil {
					list = append(list, m)
				}
			}
			res := map[string]any{"media": list, "pictureInPictureWindow": nil}
			if p := c.app.PictureInPictureWindow(); p != nil {
				res["pictureInPictureWindow"] = p.ID()
			}
			return res, nil
		}}
}

// driveMedia applies the actions of a media call, play or pause last.
func (c *call) driveMedia(n changeset.NodeID) error {
	do := func(op changeset.MediaOp, v float64) error {
		if !c.win.doc.ControlMedia(n, changeset.MediaCommand{Op: op, Value: v}) {
			return vErr(codeInvalid, "the element refused it")
		}
		return nil
	}
	flag := func(name string) (float64, error) {
		on, err := c.boolean(name, false)
		if on {
			return 1, err
		}
		return 0, err
	}
	for _, a := range []struct {
		name    string
		op      changeset.MediaOp
		boolean bool
	}{{"volume", changeset.MediaSetVolume, false}, {"muted", changeset.MediaSetMuted, true},
		{"rate", changeset.MediaSetPlaybackRate, false}, {"loop", changeset.MediaSetLoop, true}, {"seek", changeset.MediaSeek, false}} {
		if !c.has(a.name) {
			continue
		}
		read := func() (float64, error) { return c.num(a.name, 0) }
		if a.boolean {
			read = func() (float64, error) { return flag(a.name) }
		}
		v, err := read()
		if err != nil {
			return err
		}
		if err := do(a.op, v); err != nil {
			return err
		}
	}
	for _, a := range []struct {
		name    string
		on, off changeset.MediaOp
	}{{"play", changeset.MediaPlay, changeset.MediaPause}, {"pip", changeset.MediaRequestPictureInPicture, changeset.MediaExitPictureInPicture}} {
		if !c.has(a.name) {
			continue
		}
		on, err := c.boolean(a.name, false)
		if err != nil {
			return err
		}
		op := a.off
		if on {
			op = a.on
		}
		if err := do(op, 0); err != nil {
			return err
		}
	}
	return nil
}

func (w *Window) describeMedia(n *dom.Node, sel string) map[string]any {
	s, ok := w.doc.MediaState(n.ID())
	el := w.doc.Page().MediaElement(w.doc.PageID(n.ID()))
	if !ok || el == nil {
		return nil
	}
	attrs := n.Attributes()
	if sel == "" {
		sel = n.Tag()
		if id := attrs["id"]; id != "" {
			sel = "#" + id
		}
	}
	var duration, failure any
	if !math.IsNaN(s.Duration) && !math.IsInf(s.Duration, 0) {
		duration = s.Duration
	}
	if e := el.Error(); e != nil {
		failure = map[string]any{"code": int(e.Code), "message": e.Message}
	}
	shown := 0
	if w.mh != nil {
		if p := w.mh.players[w.doc.PageID(n.ID())]; p != nil {
			shown = p.shown
		}
	}
	_, controls := attrs["controls"]
	return map[string]any{"selector": sel, "tag": n.Tag(), "src": attrs["src"], "paused": s.Paused, "ended": s.Ended,
		"seeking": el.Seeking(), "currentTime": s.CurrentTime, "duration": duration, "readyState": int(el.ReadyState()),
		"networkState": s.NetworkState, "error": failure, "volume": s.Volume, "muted": s.Muted, "playbackRate": s.PlaybackRate,
		"loop": s.Loop, "controls": controls, "videoWidth": el.VideoWidth(), "videoHeight": el.VideoHeight(),
		"fullscreen": s.Fullscreen, "picturesShown": shown, "picturesDropped": 0, "soundDevice": w.app.SoundAvailable(),
		"pictureInPicture": s.PictureInPicture}
}
