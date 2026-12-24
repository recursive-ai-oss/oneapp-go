package oneapp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"io"
	"math"
	"net/url"
	"strings"
	"time"

	"recursiveai.org/go/oneplatform/media"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// mediaSource is what the player needs of a [media.Reader]; tests give their
// own, since not every system decodes video.
type mediaSource interface {
	Info() media.Info
	ReadFrame(*media.Frame) error
	ReadAudio() (media.Block, error)
	Seek(time.Duration) error
	Close() error
}

// openSource opens a file by name or, when data is not nil, those bytes.
var openSource = func(name string, data []byte) (mediaSource, error) {
	var r *media.Reader
	var err error
	if data != nil {
		r, err = media.NewReader(bytes.NewReader(data), int64(len(data)))
	} else {
		r, err = media.Open(name)
	}
	if err != nil {
		return nil, err // not r: a nil *Reader is not a nil source
	}
	return r, nil
}

var errNetworkMedia = errors.New("oneapp: media from a network address is not played")

// mediaHost plays the audio and video elements of one window. The system
// decodes (see oneplatform's media package) and plays the sound, whose
// position is then the element's clock. Without sound, or without a sound
// server, a clock stands in for it and keeps the position, the events and the
// pictures.
type mediaHost struct {
	w       *Window
	players map[onerender.NodeID]*mediaPlayer
}

func newMediaHost(w *Window) *mediaHost {
	return &mediaHost{w: w, players: map[onerender.NodeID]*mediaPlayer{}}
}

// CanPlayType implements onerender.MediaHost.
func (h *mediaHost) CanPlayType(mimeType string) onerender.CanPlay {
	switch media.CanPlayType(mimeType).String() {
	case "probably":
		return onerender.CanPlayProbably
	case "maybe":
		return onerender.CanPlayMaybe
	}
	return 0
}

// Open implements onerender.MediaHost. It takes any resource and reports how
// it went afterwards, so that the element's listeners hear of a failure; only
// a <source> child is refused at once, which makes the engine try the next.
func (h *mediaHost) Open(req onerender.MediaRequest) (onerender.MediaPlayer, error) {
	if req.URL == pipAddress {
		return h.w.app.mirror(req)
	}
	p := &mediaPlayer{h: h, req: req, rate: req.Rate, duration: math.NaN(), volume: 1}
	h.players[req.Element] = p
	p.after(0, p.load)
	return p, nil
}

// SetFullscreen implements onerender.MediaFullscreenHost for the button of an
// element's own controls.
func (h *mediaHost) SetFullscreen(element onerender.NodeID, enter bool) {
	if enter {
		h.w.RequestFullscreen(h.w.doc.NodeOf(element))
	} else {
		h.w.ExitFullscreen()
	}
}

// fullscreenChanged tells the elements which of them fills the screen.
func (h *mediaHost) fullscreenChanged(element changeset.NodeID) {
	for id, p := range h.players {
		p.emit(func() { p.req.Sink.FullscreenChanged(element != 0 && h.w.doc.PageID(element) == id) })
	}
}

func (h *mediaHost) closeAll() {
	for _, p := range h.players {
		p.Close()
	}
}

// mediaPlayer is one open resource. All of it belongs to the UI goroutine;
// the decoder runs on its own and hears which time to show through want.
type mediaPlayer struct {
	h   *mediaHost
	req onerender.MediaRequest

	closed, loaded, playing bool
	video                   bool
	duration, rate          float64
	base                    float64 // the position at since
	since                   time.Time
	step                    time.Duration
	tick                    *oneui.Timer
	want                    chan float64

	volume float64
	muted  bool
	// sound plays the audio track, if the resource has one; data and name
	// open it a second time, so that it is read apart from the pictures.
	sound *sound
	name  string
	data  []byte

	last          image.Image // the picture shown
	width, height int
	shown         int
}

// after runs fn on the UI goroutine once delay has passed, unless the player
// is closed by then.
func (p *mediaPlayer) after(delay time.Duration, fn func()) *oneui.Timer {
	return p.h.w.app.sched.Schedule(delay, func() {
		if !p.closed {
			fn()
		}
	})
}

// emit calls a sink method: its events run component handlers, whose changes
// apply once it returns.
func (p *mediaPlayer) emit(fn func()) {
	if p.closed || p.h.w.closed {
		return
	}
	if err := p.h.w.doc.Guard(fn); err != nil {
		p.h.w.errs = append(p.h.w.errs, err)
	}
	p.h.w.doc.MarkDirty()
}

func (p *mediaPlayer) fail(err error) {
	code := onerender.MediaErrSrcNotSupported
	if errors.Is(err, errNetworkMedia) {
		code = onerender.MediaErrNetwork
	}
	p.emit(func() { p.req.Sink.Failed(code, err.Error()) })
}

// load finds the resource and hands it to the decoder's goroutine.
func (p *mediaPlayer) load() {
	address := p.req.URL
	var data []byte
	scheme, _, _ := strings.Cut(address, ":")
	switch strings.ToLower(scheme) {
	case "data":
		b, err := mediaData(address)
		if err != nil {
			p.fail(err)
			return
		}
		data = b
	case "http", "https":
		p.fail(errNetworkMedia)
		return
	case "file":
	default:
		// A file the app carries comes first, then a path.
		resolve, _ := p.h.w.loadResources()
		if b, ok := resolve(address); ok {
			data = b
		}
	}
	p.name, p.data = address, data
	p.want = make(chan float64, 1)
	go decodeMedia(p.h.w.app, p, p.want, address, data, openSource)
}

// mediaData is the payload of a data: URL (RFC 2397).
func mediaData(address string) ([]byte, error) {
	meta, payload, ok := strings.Cut(address, ",")
	if !ok {
		return nil, errors.New("oneapp: data URL without a comma")
	}
	text, err := url.PathUnescape(payload)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(meta)), ";base64") {
		return []byte(text), nil
	}
	text = strings.TrimRight(strings.Join(strings.Fields(text), ""), "=")
	return base64.RawStdEncoding.DecodeString(text)
}

// decodeMedia owns one open resource: it reports what it is, then decodes the
// picture for each time asked for until want is closed.
func decodeMedia(app *App, p *mediaPlayer, want <-chan float64, name string, data []byte, open func(string, []byte) (mediaSource, error)) {
	src, err := open(name, data)
	if err != nil {
		app.Post(func() { p.fail(err) })
		return
	}
	defer src.Close()
	info := src.Info()
	app.Post(func() { p.opened(info) })
	var f media.Frame
	var shownAt, until time.Duration = -1, -1
	for seconds := range want {
		if info.Video == nil {
			continue
		}
		t := time.Duration(seconds * float64(time.Second))
		if t >= shownAt && t < until {
			continue
		}
		if t < shownAt || t > until+2*time.Second {
			if err := src.Seek(t); err != nil {
				app.Post(func() { p.fail(err) })
				continue
			}
		}
		read := false
		for {
			err := src.ReadFrame(&f)
			if err != nil {
				if !errors.Is(err, io.EOF) {
					app.Post(func() { p.fail(err) })
				}
				break
			}
			read = true
			if f.Time+f.Duration > t {
				break
			}
		}
		if read {
			shownAt, until = f.Time, f.Time+max(f.Duration, time.Millisecond)
			img := pictureOf(&f, info.Video.Rotation)
			app.Post(func() { p.picture(img) })
		}
	}
}

// pictureOf copies a decoded frame, turned clockwise by degrees.
func pictureOf(f *media.Frame, degrees int) *image.RGBA {
	w, h := f.Width, f.Height
	if degrees == 90 || degrees == 270 {
		w, h = h, w
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range f.Height {
		for x := range f.Width {
			dx, dy := x, y
			switch degrees {
			case 90:
				dx, dy = f.Height-1-y, x
			case 180:
				dx, dy = f.Width-1-x, f.Height-1-y
			case 270:
				dx, dy = y, f.Width-1-x
			}
			s, d := f.Pix[(y*f.Width+x)*4:], img.Pix[dy*img.Stride+dx*4:]
			d[0], d[1], d[2], d[3] = s[2], s[1], s[0], 0xff
		}
	}
	return img
}

func (p *mediaPlayer) opened(info media.Info) {
	if p.closed {
		return
	}
	if info.Audio == nil && info.Video == nil {
		p.fail(media.ErrUnsupported)
		return
	}
	if info.Duration > 0 {
		p.duration = info.Duration.Seconds()
	}
	p.step = 100 * time.Millisecond
	if v := info.Video; v != nil {
		p.video, p.width, p.height = true, v.Width, v.Height
		if v.Rotation == 90 || v.Rotation == 270 {
			p.width, p.height = v.Height, v.Width
		}
		if v.FrameRate > 0 {
			p.step = min(max(time.Duration(float64(time.Second)/v.FrameRate), 10*time.Millisecond), p.step)
		}
	}
	p.loaded = true
	p.since = time.Now() // a play asked for before now starts here
	if info.Audio != nil && p.h.w.app.audible() {
		open, name, data := openSource, p.name, p.data
		p.sound = newSound(p.h.w.app.soundName(), p.soundState(), toDuration(p.base),
			func() (mediaSource, error) { return open(name, data) })
	}
	p.emit(func() {
		if !math.IsNaN(p.duration) {
			p.req.Sink.BufferedChanged([]onerender.TimeRange{{Start: 0, End: p.duration}})
		}
		p.req.Sink.MetadataLoaded(p.duration, p.width, p.height)
		p.req.Sink.ReadyStateChanged(onerender.MediaHaveEnoughData)
	})
	p.show()
	p.schedule()
}

func (p *mediaPlayer) position() float64 {
	t := p.base
	heard := false
	if p.sound != nil {
		if at, ok := p.sound.clock(); ok {
			// The wall clock goes on from here should the sound stop.
			t, heard = at.Seconds(), true
			p.base, p.since = t, time.Now()
		}
	}
	if !heard && p.playing && p.loaded {
		t += time.Since(p.since).Seconds() * p.rate
	}
	if !math.IsNaN(p.duration) {
		t = min(t, p.duration)
	}
	return t
}

// show asks the decoder for the picture of the position, dropping a request
// it has not got to.
func (p *mediaPlayer) show() {
	if !p.video || p.want == nil {
		return
	}
	select {
	case <-p.want:
	default:
	}
	p.want <- p.position()
}

func (p *mediaPlayer) picture(img image.Image) {
	if p.closed {
		return
	}
	p.last = img
	p.shown++
	p.emit(func() { p.req.Sink.FrameReady(onerender.MediaFrame{Image: img}) })
	p.h.w.app.pictureChanged(p)
}

// schedule sets the one timer a playing resource has; a paused one has none.
func (p *mediaPlayer) schedule() {
	if p.tick != nil {
		p.tick.Stop()
		p.tick = nil
	}
	if p.closed || !p.playing || !p.loaded {
		return
	}
	delay := p.step
	if !math.IsNaN(p.duration) && p.rate > 0 {
		left := time.Duration((p.duration - p.position()) / p.rate * float64(time.Second))
		least := time.Millisecond
		if p.sound != nil {
			least = 5 * time.Millisecond // the sound's clock moves in steps
		}
		delay = max(min(delay, left), least)
	}
	p.tick = p.after(delay, p.advance)
}

func (p *mediaPlayer) advance() {
	pos := p.position()
	if !math.IsNaN(p.duration) && pos >= p.duration {
		p.base, p.since = p.duration, time.Now()
		loop := false
		if el := p.h.w.doc.Page().MediaElement(p.req.Element); el != nil {
			loop = el.Loop()
		}
		if !loop {
			p.playing = false
			p.tellSound()
		}
		// A looping element answers by seeking to the start.
		p.emit(p.req.Sink.Ended)
	} else {
		p.emit(func() { p.req.Sink.TimeUpdated(pos) })
		p.show()
	}
	p.schedule()
}

// Play implements onerender.MediaPlayer.
func (p *mediaPlayer) Play() {
	if p.playing {
		return
	}
	p.playing, p.since = true, time.Now()
	if p.sound != nil && p.sound.err() != nil {
		p.sound.to(toDuration(p.base)) // the server may be back
	}
	p.tellSound()
	p.schedule()
}

// Pause implements onerender.MediaPlayer.
func (p *mediaPlayer) Pause() {
	if !p.playing {
		return
	}
	p.base = p.position()
	p.playing = false
	p.tellSound()
	p.schedule()
	if p.loaded {
		p.emit(func() { p.req.Sink.TimeUpdated(p.base) })
	}
}

// Seek implements onerender.MediaPlayer.
func (p *mediaPlayer) Seek(to float64) {
	p.base, p.since = to, time.Now()
	if p.sound != nil {
		p.sound.to(toDuration(to))
	}
	p.after(0, func() {
		p.emit(p.req.Sink.Seeked)
		p.show()
		p.schedule()
	})
}

// SetPlaybackRate implements onerender.MediaPlayer.
func (p *mediaPlayer) SetPlaybackRate(rate float64) {
	p.base, p.since = p.position(), time.Now()
	p.rate = rate
	if p.sound != nil {
		p.tellSound()
		p.sound.to(toDuration(p.base))
	}
	p.schedule()
}

// SetVolume implements onerender.MediaPlayer.
func (p *mediaPlayer) SetVolume(v float64) {
	p.volume = v
	p.tellSound()
}

// SetMuted implements onerender.MediaPlayer.
func (p *mediaPlayer) SetMuted(muted bool) {
	p.muted = muted
	p.tellSound()
}

func (p *mediaPlayer) soundState() soundState {
	return soundState{playing: p.playing, muted: p.muted, volume: p.volume, rate: p.rate}
}

func (p *mediaPlayer) tellSound() {
	if p.sound != nil {
		st := p.soundState()
		p.sound.set(func(s *soundState) { *s = st })
	}
}

func toDuration(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// Close implements onerender.MediaPlayer.
func (p *mediaPlayer) Close() {
	if p.closed {
		return
	}
	p.closed = true
	if p.tick != nil {
		p.tick.Stop()
	}
	if p.want != nil {
		close(p.want)
	}
	if p.sound != nil {
		p.sound.close()
	}
	if p.h.players[p.req.Element] == p {
		delete(p.h.players, p.req.Element)
	}
	p.h.w.app.pictureGone(p)
}
