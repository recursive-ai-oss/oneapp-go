package oneapp

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform/audio"
	"recursiveai.org/go/oneplatform/media"
)

// toneSource is a second of sound in blocks of 10 ms at 1000 frames a second.
type toneSource struct {
	clipSource
	at int
}

func (s *toneSource) Seek(t time.Duration) error { s.at = int(t / time.Millisecond); return nil }

func (s *toneSource) ReadAudio() (media.Block, error) {
	if s.at >= 1000 {
		return media.Block{}, io.EOF
	}
	s.at += 10
	return media.Block{Samples: make([]float32, 10)}, nil
}

func (s *toneSource) Info() media.Info {
	return media.Info{Duration: time.Second, Audio: &media.AudioTrack{SampleRate: 1000, Channels: 1}}
}

// speaker hears what is written only when the test says so.
type speaker struct {
	mu             sync.Mutex
	change         *sync.Cond
	heard, written int
	room           int
	flushes        int
	paused, muted  bool
	hold           bool // the queue does not play out
	volume         float64
	fail           error
}

func newSpeaker() *speaker {
	s := &speaker{room: 100, volume: 1}
	s.change = sync.NewCond(&s.mu)
	return s
}

func (s *speaker) do(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
	s.change.Broadcast()
}

func (s *speaker) Write(p []float32) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	flushes := s.flushes
	for s.fail == nil && s.flushes == flushes && s.written-s.heard >= s.room {
		s.change.Wait()
	}
	switch {
	case s.fail != nil:
		return 0, s.fail
	case s.flushes != flushes:
		return 0, audio.ErrFlushed
	}
	s.written += len(p)
	return len(p), nil
}

func (s *speaker) Flush() error {
	s.do(func() { s.flushes++; s.heard, s.written = 0, 0 })
	return nil
}
func (s *speaker) Pause() error              { s.do(func() { s.paused = true }); return nil }
func (s *speaker) Resume() error             { s.do(func() { s.paused = false }); return nil }
func (s *speaker) SetMuted(m bool) error     { s.do(func() { s.muted = m }); return nil }
func (s *speaker) SetVolume(v float64) error { s.do(func() { s.volume = v }); return nil }
func (s *speaker) Drain(ctx context.Context) error {
	stop := context.AfterFunc(ctx, func() { s.do(func() {}) })
	defer stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	for (s.paused || s.hold) && ctx.Err() == nil && s.fail == nil {
		s.change.Wait()
	}
	if ctx.Err() == nil {
		s.heard = s.written
	}
	return ctx.Err()
}
func (s *speaker) Close() error { s.do(func() { s.fail = errors.New("closed") }); return nil }
func (s *speaker) Position() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.heard) * time.Millisecond
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never: " + what)
		}
	}
}

func useSpeaker(t *testing.T, s *speaker, err error) {
	open := openSink
	openSink = func(string, audio.Format) (soundSink, error) {
		if err != nil {
			return nil, err
		}
		return s, nil
	}
	t.Cleanup(func() { openSink = open })
}

// The element's time is what the speaker has heard, through pause, seek and
// the end of the track.
func TestSoundIsTheClock(t *testing.T) {
	sp := newSpeaker()
	useSpeaker(t, sp, nil)
	s := newSound("test", soundState{volume: 0.5, rate: 1}, 0,
		func() (mediaSource, error) { return &toneSource{}, nil })
	defer s.close()
	at := func() time.Duration {
		d, ok := s.clock()
		if !ok {
			t.Fatal("the sound stopped keeping time")
		}
		return d
	}
	time.Sleep(10 * time.Millisecond)
	if at() != 0 || sp.written != 0 {
		t.Fatal("sound before play")
	}
	s.set(func(st *soundState) { st.playing = true })
	wait(t, "a full queue", func() bool { sp.mu.Lock(); defer sp.mu.Unlock(); return sp.written == 100 })
	if at() != 0 || sp.volume != 0.5 {
		t.Fatal(at(), sp.volume)
	}
	sp.do(func() { sp.heard = 40 })
	if at() != 40*time.Millisecond {
		t.Fatal(at())
	}
	s.set(func(st *soundState) { st.playing, st.muted = false, true })
	wait(t, "pause and mute", func() bool { sp.mu.Lock(); defer sp.mu.Unlock(); return sp.paused && sp.muted })
	s.to(900 * time.Millisecond)
	if at() != 900*time.Millisecond {
		t.Fatal("during a seek", at())
	}
	// The last 100 ms are queued anew.
	wait(t, "the seek", func() bool { sp.mu.Lock(); defer sp.mu.Unlock(); return sp.written == 100 && sp.heard == 0 })
	s.set(func(st *soundState) { st.playing = true })
	sp.do(func() { sp.room = 1000 })
	wait(t, "the end", func() bool { _, ok := s.clock(); return !ok })
	if s.err() != nil {
		t.Error(s.err())
	}
	// A seek brings the sound back.
	s.to(0)
	if at() != 0 {
		t.Error(at())
	}
}

func TestNoSoundServerLeavesTheClock(t *testing.T) {
	useSpeaker(t, nil, audio.ErrNoServer)
	s := newSound("test", soundState{playing: true, volume: 1, rate: 1}, 0,
		func() (mediaSource, error) { return &toneSource{}, nil })
	defer s.close()
	wait(t, "the failure", func() bool { return errors.Is(s.err(), audio.ErrNoServer) })
	if _, ok := s.clock(); ok {
		t.Error("a silent sound keeps time")
	}
}

// An element's currentTime follows the speaker, and ends with its sound.
func TestElementFollowsSound(t *testing.T) {
	sp := newSpeaker()
	sp.hold = true
	useSpeaker(t, sp, nil)
	soundInHeadless = true
	t.Cleanup(func() { soundInHeadless = false })
	_, c, until := startMedia(t)
	until("metadata", func() bool { return c.has("a:loadedmetadata") })
	if err := c.sound.Media().SetVolume(0.25); err != nil {
		t.Fatal(err)
	}
	if err := c.sound.Media().Play(); err != nil {
		t.Fatal(err)
	}
	until("a full queue", func() bool { sp.mu.Lock(); defer sp.mu.Unlock(); return sp.written >= 100 })
	// Longer than the sound: nothing moves while nothing is heard.
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); {
		until("a step", func() bool { return true })
	}
	if s := mediaState(t, &c.sound); s.CurrentTime != 0 || s.Ended || sp.volume != 0.25 {
		t.Fatalf("before anything is heard: %+v, volume %v", s, sp.volume)
	}
	// The sound of the fixture is 0.2 s at 8000 frames a second; the
	// speaker's frames are milliseconds.
	sp.do(func() { sp.heard = 50 })
	until("50 ms", func() bool { return mediaState(t, &c.sound).CurrentTime == 0.05 })
	sp.do(func() { sp.hold = false })
	until("end", func() bool { return c.has("a:ended") })
	if s := mediaState(t, &c.sound); s.CurrentTime != 0.2 || !s.Paused {
		t.Errorf("at the end: %+v", s)
	}
}
