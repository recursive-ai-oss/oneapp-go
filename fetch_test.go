package oneapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"slices"
	"testing"
	"time"

	"recursiveai.org/go/onerender"
)

func TestFetchedPictureArrivesLater(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 60, 30))); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	calls := make(chan string, 8)
	app, w := headlessPage(t, `<img id="a" src="http://host.test/pic.png"><img src="http://host.test/pic.png"><img id="gone" src="http://host.test/gone.png">`,
		WithFetcher(func(ctx context.Context, u string) ([]byte, error) {
			calls <- u
			<-release
			if u == "http://host.test/gone.png" {
				return nil, errors.New("404")
			}
			return pic.Bytes(), nil
		}))
	var events []string
	for _, sel := range []string{"#a", "#gone"} {
		id, _ := w.doc.Find(sel)
		for _, typ := range []string{onerender.EventLoad, onerender.EventError} {
			w.doc.Page().AddEventListener(w.doc.PageID(id), typ, func(e *onerender.Event) { events = append(events, sel+":"+e.Type) }, onerender.ListenerOptions{})
		}
	}
	if r, _ := w.boundsOf("#a"); r.Width == 60 {
		t.Fatalf("sized before the answer: %v", r)
	}
	close(release)
	for end := time.Now().Add(5 * time.Second); ; {
		app.settle()
		if r, _ := w.boundsOf("#a"); r.Width == 60 && r.Height == 30 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the picture never arrived")
		}
		time.Sleep(5 * time.Millisecond)
	}
	app.settle()
	slices.Sort(events)
	if want := []string{"#a:load", "#gone:error"}; !slices.Equal(events, want) {
		t.Errorf("events %v, want %v", events, want)
	}
	if n := len(calls); n != 2 {
		t.Errorf("%d fetches, want one per address", n)
	}
}
