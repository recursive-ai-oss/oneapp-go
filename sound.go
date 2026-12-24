package oneapp

import (
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"recursiveai.org/go/oneplatform/audio"
	"recursiveai.org/go/oneplatform/media"
)

// soundSink is what plays a track's samples: an *audio.Stream.
type soundSink interface {
	Write([]float32) (int, error)
	Pause() error
	Resume() error
	Flush() error
	Drain(context.Context) error
	SetVolume(float64) error
	SetMuted(bool) error
	Position() time.Duration
	Close() error
}

var openSink = func(app string, f audio.Format) (soundSink, error) {
	s, err := audio.Open(f, audio.WithAppName(app))
	if err != nil {
		return nil, err // not s: a nil *Stream is not a nil sink
	}
	return s, nil
}

// soundState is what the element asks of its sound.
type soundState struct {
	playing, muted bool
	volume, rate   float64
}

// sound plays the audio track of one element. The UI goroutine tells it what
// the element does; a goroutine of its own decodes and writes, and another
// passes pause and volume on, so that they take effect while a write waits.
// While the sound is heard it is the element's clock.
type sound struct {
	app string

	mu     sync.Mutex
	change *sync.Cond
	want   soundState
	// Each seek raises gen; the feeder has followed it once done is equal.
	// seek is where the last one went.
	seek      time.Duration
	gen, done int
	// flushed is closed when the flush a seek started has been sent.
	flushed chan struct{}
	closed  bool
	sink    soundSink
	cancel  context.CancelFunc // ends a drain
	// base is the file's time of the sink's position zero and speed the
	// file's seconds per second of the sink.
	base  time.Duration
	speed float64
	// off is set when nothing is heard: no server, or the track has ended.
	// The element then runs on the wall clock.
	off    bool
	failed error
}

// newSound starts playing what open returns, which the sound closes. Nothing
// is opened until the element first plays.
func newSound(app string, st soundState, at time.Duration, open func() (mediaSource, error)) *sound {
	s := &sound{app: app, want: st, seek: at, gen: 1, base: at, speed: 1}
	s.change = sync.NewCond(&s.mu)
	go s.feed(open)
	return s
}

// set changes what the element asks. It never waits for the sound server.
func (s *sound) set(change func(*soundState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.want
	change(&s.want)
	if was == s.want {
		return
	}
	if s.sink != nil {
		go s.apply(s.sink)
	}
	s.change.Broadcast()
}

// apply brings the sink to what is wanted now.
func (s *sound) apply(sink soundSink) {
	s.mu.Lock()
	want := s.want
	s.mu.Unlock()
	// A sink that fails here fails the next write too, which handles it.
	sink.SetVolume(want.volume)
	sink.SetMuted(want.muted)
	if want.playing {
		sink.Resume()
	} else {
		sink.Pause()
	}
	s.mu.Lock()
	again := s.want != want
	s.mu.Unlock()
	if again {
		s.apply(sink)
	}
}

// to makes the sound go on from t.
func (s *sound) to(t time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seek, s.base, s.off, s.failed = t, t, false, nil
	s.gen++
	if s.cancel != nil {
		s.cancel()
	}
	if sink := s.sink; sink != nil {
		// Ends a waiting write; the feeder flushes again before it goes on.
		before, after := s.flushed, make(chan struct{})
		s.flushed = after
		go func() {
			defer close(after)
			if before != nil {
				<-before
			}
			sink.Flush()
		}()
	}
	s.change.Broadcast()
}

// clock is the file's time as heard, and whether the sound keeps time: it
// does not without a server or past the end of the track.
func (s *sound) clock() (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.off:
		return 0, false
	case s.gen != s.done || s.sink == nil:
		return s.base, true // hold until the sound is under way
	}
	return s.base + time.Duration(float64(s.sink.Position())*s.speed), true
}

// err is why the sound is silent, if it failed.
func (s *sound) err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

func (s *sound) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed, s.off = true, true
	if s.cancel != nil {
		s.cancel()
	}
	if s.sink != nil {
		go s.sink.Close()
		s.sink = nil
	}
	s.change.Broadcast()
}

// silence gives the clock back to the element, at the time heard so far,
// unless a newer seek than gen has been asked for. err is why, or nil at the
// end of the track.
func (s *sound) silence(gen int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gen == gen {
		s.off, s.failed, s.done = true, err, gen
	}
}

func (s *sound) drop(sink soundSink) {
	s.mu.Lock()
	if s.sink == sink {
		s.sink = nil
	}
	s.mu.Unlock()
	sink.Close()
}

// The playback rates that are heard; browsers mute outside them too.
const minSpeed, maxSpeed = 0.25, 4

// feed decodes and writes until the sound is closed.
func (s *sound) feed(open func() (mediaSource, error)) {
	var src mediaSource
	var sink soundSink
	var speed float64
	var pending []float32
	gen := 0      // the seek being followed
	over := false // the track is played out, or cannot be
	defer func() {
		if src != nil {
			src.Close()
		}
		if sink != nil {
			sink.Close()
		}
	}()
	for {
		s.mu.Lock()
		// Nothing to do while the track is over, or before the first play.
		for !s.closed && (over && s.gen == gen || sink == nil && !s.want.playing) {
			s.change.Wait()
		}
		if s.closed {
			s.mu.Unlock()
			return
		}
		want, seek, at, flushed := s.want, s.gen != gen, s.seek, s.flushed
		gen = s.gen
		s.mu.Unlock()
		if sink != nil && want.rate != speed {
			// The system resamples: another rate is another stream.
			s.drop(sink)
			sink, seek = nil, true
		}
		if want.rate < minSpeed || want.rate > maxSpeed {
			over = true
			s.silence(gen, nil)
			continue
		}
		if src == nil {
			opened, err := open()
			if err != nil {
				over = true
				s.silence(gen, err)
				continue
			}
			src, seek = opened, true
		}
		if sink == nil {
			seek = true
		}
		if seek {
			over, pending = false, nil
			if sink != nil {
				if flushed != nil {
					<-flushed
				}
				if err := sink.Flush(); err != nil {
					s.drop(sink)
					sink = nil
				}
			}
			if err := src.Seek(at); err != nil {
				over = true
				s.silence(gen, err)
				continue
			}
		}
		if sink == nil {
			track := src.Info().Audio
			if track == nil {
				over = true
				s.silence(gen, media.ErrUnsupported)
				continue
			}
			speed = want.rate
			rate := min(max(int(float64(track.SampleRate)*speed), 1000), 384000)
			opened, err := openSink(s.app, audio.Format{Rate: rate, Channels: track.Channels})
			outputLost.Store(err != nil)
			if err != nil {
				over = true
				s.silence(gen, err)
				continue
			}
			sink = opened
			s.mu.Lock()
			if !s.closed {
				s.sink, s.speed = sink, speed
			}
			s.mu.Unlock()
			s.apply(sink)
		}
		if seek {
			// The sink's position is zero from here.
			s.mu.Lock()
			if s.gen == gen {
				s.base, s.done = at, gen
			}
			s.mu.Unlock()
		}
		if pending == nil {
			block, err := src.ReadAudio()
			if errors.Is(err, io.EOF) {
				over = true
				s.finish(sink, gen)
				continue
			}
			if err != nil {
				over = true
				s.silence(gen, err)
				continue
			}
			pending = block.Samples
		}
		_, err := sink.Write(pending)
		switch {
		case err == nil, errors.Is(err, audio.ErrFlushed): // then comes the seek that flushed
			pending = nil
		default:
			// The server went away. The element runs on the clock until the
			// next seek or play tries again.
			s.silence(gen, err)
			s.drop(sink)
			sink, over = nil, true
		}
	}
}

// finish waits for the end of the track to be heard.
func (s *sound) finish(sink soundSink, gen int) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.mu.Lock()
	if s.gen != gen || s.closed {
		s.mu.Unlock()
		return
	}
	s.cancel = cancel
	s.mu.Unlock()
	err := sink.Drain(ctx)
	s.mu.Lock()
	s.cancel = nil
	s.mu.Unlock()
	if ctx.Err() == nil {
		s.silence(gen, err)
	}
}

// soundInHeadless lets a test with its own sink hear a headless app.
var soundInHeadless bool

// audible reports whether media is heard. A headless app, as under test or a
// harness, makes no sound on the machine it runs on: the clock keeps its time.
func (a *App) audible() bool { return !a.cfg.Headless || soundInHeadless }

// soundName names the app to the system's volume control.
func (a *App) soundName() string {
	if a.cfg.DisplayName != "" {
		return a.cfg.DisplayName
	}
	return a.cfg.Title
}

// outputLost is set while the system's sound output cannot be opened.
var outputLost atomic.Bool

// SoundAvailable reports whether the app's audio and video elements can be
// heard: false for a headless app, on a system there is no sound output for,
// and after opening the output failed, until it opens again. Before anything
// has played it says what the system supports. Elements play either way, their
// positions and events kept by a clock.
func (a *App) SoundAvailable() bool {
	switch runtime.GOOS {
	case "linux", "windows", "darwin":
		return a.audible() && !outputLost.Load()
	}
	return false
}
