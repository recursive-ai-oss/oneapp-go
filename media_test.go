package oneapp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneplatform/media"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// clipSource stands for a half-second video, which not every system decodes.
type clipSource struct{ at time.Duration }

func (s *clipSource) Info() media.Info {
	return media.Info{Duration: 500 * time.Millisecond, Video: &media.VideoTrack{Width: 64, Height: 36, FrameRate: 20}}
}

func (s *clipSource) ReadFrame(f *media.Frame) error {
	if s.at >= 500*time.Millisecond {
		return io.EOF
	}
	*f = media.Frame{Width: 2, Height: 1, Pix: []byte{0, 0, 255, 255, 0, 255, 0, 255}, Time: s.at, Duration: 50 * time.Millisecond}
	s.at += 50 * time.Millisecond
	return nil
}

func (s *clipSource) Seek(t time.Duration) error {
	s.at = t.Truncate(50 * time.Millisecond)
	return nil
}
func (s *clipSource) Close() error { return nil }

func (s *clipSource) ReadAudio() (media.Block, error) { return media.Block{}, io.EOF }

type mediaComp struct {
	oneui.Base
	sound, video, other, bad oneui.ElementRef
	events                   []string
}

func (c *mediaComp) Build(parent, before changeset.NodeID) {
	ctx := c.Context()
	element := func(tag, id, src string, ref *oneui.ElementRef) {
		n := ctx.CreateElement(tag)
		ctx.SetAttribute(n, "id", id)
		for _, typ := range []string{"loadedmetadata", "play", "playing", "pause", "ended", "error", "enterpictureinpicture", "leavepictureinpicture"} {
			ctx.AddListener(n, typ, func(e *oneui.Event) { c.events = append(c.events, id+":"+e.Type) })
		}
		ctx.SetAttribute(n, "src", src)
		ctx.Insert(parent, n, before)
		c.Adopt(n)
		ref.Bind(ctx, n)
	}
	// 0.2 seconds of silence.
	wav := binary.LittleEndian.AppendUint32([]byte("RIFF"), 36+3200)
	wav = append(wav, "WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00data\x80\x0c\x00\x00"...)
	wav = append(wav, make([]byte, 3200)...)
	element("audio", "a", "data:audio/wav;base64,"+base64.StdEncoding.EncodeToString(wav), &c.sound)
	element("video", "v", "data:video/mp4;base64,AAAA", &c.video)
	element("video", "w", "data:video/mp4;base64,AAAA", &c.other)
	element("audio", "bad", "data:audio/wav;base64,bm90IGEgc291bmQ=", &c.bad)
}

func (c *mediaComp) Update(uint64) {}

func (c *mediaComp) has(e string) bool {
	return strings.Contains(" "+strings.Join(c.events, " ")+" ", " "+e+" ")
}

func startMedia(t *testing.T) (*App, *mediaComp, func(string, func() bool)) {
	t.Helper()
	open := openSource
	openSource = func(name string, data []byte) (mediaSource, error) {
		if len(data) == 3 {
			return &clipSource{}, nil
		}
		return open(name, data)
	}
	t.Cleanup(func() { openSource = open })
	c := &mediaComp{}
	app, _ := headlessPage(t, "", WithHTML(""), WithRoot(func() oneui.Component { return c }))
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); !ok(); {
			if time.Now().After(end) {
				t.Fatalf("no %s: events %v", what, c.events)
			}
			if _, err := app.Step(context.Background(), 5*time.Millisecond); err != nil {
				t.Fatal(err)
			}
		}
	}
	return app, c, until
}

func mediaState(t *testing.T, r *oneui.ElementRef) changeset.MediaState {
	t.Helper()
	s, err := r.Media().State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAudioPlaysToTheEnd(t *testing.T) {
	_, c, until := startMedia(t)
	until("metadata", func() bool { return c.has("a:loadedmetadata") })
	if err := c.sound.Media().Play(); err != nil {
		t.Fatal(err)
	}
	until("end", func() bool { return c.has("a:ended") })
	s := mediaState(t, &c.sound)
	if !s.Paused || !s.Ended || s.CurrentTime != 0.2 || s.Duration != 0.2 || len(s.Played) != 1 {
		t.Errorf("at the end: %+v", s)
	}
	for _, typ := range []string{"audio/wav", "audio/x-none"} {
		got, err := c.sound.Media().CanPlayType(typ)
		if err != nil || (got == "") != (typ == "audio/x-none") {
			t.Errorf("CanPlayType(%s) = %q, %v", typ, got, err)
		}
	}
	until("error", func() bool { return c.has("bad:error") })
	_ = c.bad.Media().Play()
	if s := mediaState(t, &c.bad); s.Error != changeset.MediaErrorSrcNotSupported || s.NetworkState != 3 || !s.Paused {
		t.Errorf("no media: %+v", s)
	}
}

func TestPictureInPicture(t *testing.T) {
	app, c, until := startMedia(t)
	until("metadata", func() bool {
		return c.has("v:loadedmetadata") && c.has("w:loadedmetadata") && c.has("a:loadedmetadata")
	})
	request := func(r *oneui.ElementRef) bool {
		took, err := r.Media().RequestPictureInPicture()
		if err != nil {
			t.Fatal(err)
		}
		return took
	}
	if request(&c.sound) {
		t.Error("audio floated")
	}
	if err := app.Main().RequestPictureInPicture(elementID(app, "a")); !errors.Is(err, ErrPictureInPicture) {
		t.Error("audio floated from the window:", err)
	}
	if !request(&c.video) {
		t.Fatal("video did not float")
	}
	small := app.PictureInPictureWindow()
	if small == nil || !small.KeepAbove() || app.Main().PictureInPictureElement() != elementID(app, "v") || !mediaState(t, &c.video).PictureInPicture {
		t.Fatal("no small window kept above for #v")
	}
	// The decoded picture (a red and a green pixel) is painted in both windows.
	for name, w := range map[string]*Window{"page": app.Main(), "small": small} {
		var red, green bool
		until("picture in the "+name+" window", func() bool {
			img, _ := w.Capture(CaptureWindow)
			if img == nil {
				return false
			}
			for i := 0; i+3 < len(img.Pix); i += 4 {
				p := img.Pix[i : i+3]
				red = red || p[0] > 240 && p[1] < 10 && p[2] < 10
				green = green || p[1] > 240 && p[0] < 10 && p[2] < 10
			}
			return red && green
		})
		if dir := os.Getenv("CAPTURE_DIR"); dir != "" {
			var b bytes.Buffer
			drawn, _ := w.Capture(CaptureWindow)
			if err := png.Encode(&b, drawn); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "media-"+name+".png"), b.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !request(&c.other) || app.Main().PictureInPictureElement() != elementID(app, "w") || mediaState(t, &c.video).PictureInPicture {
		t.Error("the second request did not replace the first")
	}
	if !small.Closed() || !c.has("v:leavepictureinpicture") || !c.has("w:enterpictureinpicture") {
		t.Error("events", c.events)
	}
	app.PictureInPictureWindow().Close()
	if app.ExitPictureInPicture() || mediaState(t, &c.other).PictureInPicture || !c.has("w:leavepictureinpicture") {
		t.Error("closing the small window did not end it", c.events)
	}
}

func FuzzMediaData(f *testing.F) {
	for _, s := range []string{"data:,", "data:audio/wav;base64,UklGRg==", "data:;base64, A A", "data:%", "data:text/plain,a%20b"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if b, err := mediaData(s); err == nil && len(b) > len(s) {
			t.Errorf("%d bytes from %d", len(b), len(s))
		}
	})
}

func elementID(app *App, id string) changeset.NodeID {
	n, _ := app.Main().Page().Find("#" + id)
	return n
}
