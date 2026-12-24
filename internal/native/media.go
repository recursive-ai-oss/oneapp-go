package native

import (
	"math"

	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/changeset"
)

// mediaExtra is the state of a media element the engine does not keep.
type mediaExtra struct {
	defaultRate float64 // 0 means 1
	changePitch bool    // preservesPitch is false
	played      bool
}

func (d *Document) extra(n changeset.NodeID) *mediaExtra {
	x := d.playback[n]
	if x == nil {
		if d.playback == nil {
			d.playback = map[changeset.NodeID]*mediaExtra{}
		}
		x = &mediaExtra{}
		d.playback[n] = x
	}
	return x
}

func (d *Document) mediaElement(n changeset.NodeID) *onerender.MediaElement {
	p := d.PageID(n)
	if p == onerender.NoNode {
		return nil
	}
	return d.page.MediaElement(p)
}

// openMedia loads the audio and video elements a set created, once their
// listeners are in place. An audio element without controls is never painted,
// which is otherwise what makes the page look at it.
func (d *Document) openMedia(created []changeset.NodeID) {
	for _, id := range created {
		if n := d.ref.Node(id); n != nil && (n.Tag() == "audio" || n.Tag() == "video") {
			_ = d.Guard(func() { d.mediaElement(id) })
		}
	}
}

// MediaState implements [changeset.MediaHost] for the page's audio and video
// elements. ok is false for any other node.
func (d *Document) MediaState(n changeset.NodeID) (changeset.MediaState, bool) {
	d.settle()
	var el *onerender.MediaElement
	_ = d.Guard(func() { el = d.mediaElement(n) })
	if el == nil {
		return changeset.MediaState{}, false
	}
	x := d.extra(n)
	s := changeset.MediaState{
		CurrentTime: el.CurrentTime(), Duration: el.Duration(), Volume: el.Volume(),
		PlaybackRate: el.PlaybackRate(), DefaultPlaybackRate: x.defaultRate,
		Paused: el.Paused(), Ended: el.Ended(), Muted: el.Muted(), Loop: el.Loop(),
		PreservesPitch: !x.changePitch, PictureInPicture: el.PictureInPicture(),
		Fullscreen:   el.Fullscreen() || d.fs != nil && d.fs.FullscreenElement() == n,
		NetworkState: int(el.NetworkState()), CurrentSrc: el.CurrentSrc(),
	}
	if s.DefaultPlaybackRate == 0 {
		s.DefaultPlaybackRate = 1
	}
	_, s.DisablePictureInPicture = d.ref.Node(n).Attributes()["disablepictureinpicture"]
	if e := el.Error(); e != nil {
		s.Error = changeset.MediaError(e.Code) // both are MediaError.code
	}
	for _, r := range el.Buffered() {
		s.Buffered = append(s.Buffered, changeset.TimeRange{Start: r.Start, End: r.End})
	}
	if el.ReadyState() >= onerender.MediaHaveMetadata && !math.IsNaN(s.Duration) && !math.IsInf(s.Duration, 0) {
		s.Seekable = []changeset.TimeRange{{Start: 0, End: s.Duration}}
	}
	if x.played && s.CurrentTime > 0 {
		s.Played = []changeset.TimeRange{{Start: 0, End: s.CurrentTime}}
	}
	return s, true
}

// CanPlayType implements [changeset.MediaHost]: HTMLMediaElement.canPlayType
// as the page's media host answers it, "" without one.
func (d *Document) CanPlayType(n changeset.NodeID, mimeType string) string {
	var answer string
	_ = d.Guard(func() {
		if el := d.mediaElement(n); el != nil {
			answer = el.CanPlayType(mimeType).String()
		}
	})
	return answer
}

// ControlMedia implements [changeset.MediaHost]. The element's events are
// dispatched before it returns. It reports false for a node that is no media
// element and for a fullscreen or picture-in-picture request that cannot be
// carried out.
func (d *Document) ControlMedia(n changeset.NodeID, cmd changeset.MediaCommand) bool {
	d.settle()
	v, on := cmd.Value, cmd.Value != 0
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return false
	}
	took := false
	_ = d.Guard(func() {
		el := d.mediaElement(n)
		if el == nil {
			return
		}
		took = true
		p, x := d.PageID(n), d.extra(n)
		attribute := func(name string, set bool) {
			d.editAttribute(onerender.AttributeEdit{Node: p, Name: name, Remove: !set})
		}
		switch cmd.Op {
		case changeset.MediaPlay:
			// A resource that is not supported stays paused (HTML, play()).
			if e := el.Error(); e == nil || e.Code != onerender.MediaErrSrcNotSupported {
				x.played = true
				d.report(el.Play())
			}
		case changeset.MediaPause:
			el.Pause()
		case changeset.MediaLoad:
			x.played = false
			el.Load()
			// HTML's load algorithm sets playbackRate to defaultPlaybackRate.
			if r := x.defaultRate; r != 0 && r != el.PlaybackRate() {
				took = el.SetPlaybackRate(r) == nil
			}
		case changeset.MediaSeek, changeset.MediaFastSeek:
			took = el.SetCurrentTime(v) == nil
		case changeset.MediaSetVolume:
			took = el.SetVolume(v) == nil
		case changeset.MediaSetMuted:
			el.SetMuted(on)
		case changeset.MediaSetPlaybackRate:
			took = el.SetPlaybackRate(v) == nil
		case changeset.MediaSetDefaultPlaybackRate:
			if old := x.defaultRate; v != old && (old != 0 || v != 1) {
				x.defaultRate = v
				d.page.DispatchEvent(p, &onerender.Event{Type: "ratechange", Trusted: true})
			}
		case changeset.MediaSetPreservesPitch:
			x.changePitch = !on
		case changeset.MediaSetLoop:
			attribute("loop", on)
		case changeset.MediaSetDisablePictureInPicture:
			attribute("disablepictureinpicture", on)
			if on && el.PictureInPicture() {
				took = el.ExitPictureInPicture() == nil
			}
		case changeset.MediaEnterFullscreen:
			if took = d.fs != nil; took {
				d.fs.RequestFullscreen(n)
			}
		case changeset.MediaExitFullscreen:
			if d.fs != nil && d.fs.FullscreenElement() == n {
				d.fs.ExitFullscreen()
			}
		case changeset.MediaRequestPictureInPicture:
			// Picture-in-Picture: refused before the metadata, and for a
			// video that disables it.
			_, disabled := d.ref.Node(n).Attributes()["disablepictureinpicture"]
			took = !disabled && el.ReadyState() >= onerender.MediaHaveMetadata &&
				(el.PictureInPicture() || el.RequestPictureInPicture() == nil && el.PictureInPicture())
		case changeset.MediaExitPictureInPicture:
			took = el.PictureInPicture() && el.ExitPictureInPicture() == nil
		default:
			took = false
		}
	})
	d.dirty = true
	return took
}

var _ changeset.MediaHost = (*Document)(nil)
