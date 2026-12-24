package browser

import (
	"errors"
	"testing"

	"recursiveai.org/go/oneapp/router"
)

// fakeHistory is a session history as HTML describes it; traverse delivers its
// popstate later, when the test calls arrive.
type fakeHistory struct {
	entries []struct {
		id, index int
		url       string
	}
	pos, pending int
	doc          string
}

func (f *fakeHistory) location() string { return f.entries[f.pos].url }
func (f *fakeHistory) state() (int, int, bool) {
	e := f.entries[f.pos]
	return e.id, e.index, e.id != 0
}
func (f *fakeHistory) replace(id, index int, url string) {
	f.entries[f.pos].id, f.entries[f.pos].index, f.entries[f.pos].url = id, index, url
}
func (f *fakeHistory) push(id, index int, url string) {
	f.entries = append(f.entries[:f.pos+1], f.entries[f.pos])
	f.pos++
	f.replace(id, index, url)
}
func (f *fakeHistory) traverse(d int)       { f.pending += d }
func (f *fakeHistory) arrive(s *routerSync) { f.pos += f.pending; f.pending = 0; s.popped() }
func (f *fakeHistory) title() string        { return f.doc }
func (f *fakeHistory) setTitle(t string)    { f.doc = t }

func TestRouterFollowsHistory(t *testing.T) {
	r, err := router.New(router.Route{Name: "settings", Pattern: "/settings"}, router.Route{Name: "item", Pattern: "/items/{id}"})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeHistory{doc: "App"}
	f.entries = append(f.entries, struct {
		id, index int
		url       string
	}{url: "/app/settings"})
	if _, err := attachRouter(r, "app", f); !errors.Is(err, ErrBasePath) {
		t.Fatalf("relative base: %v", err)
	}
	s, err := attachRouter(r, "/app/", f)
	if err != nil {
		t.Fatal(err)
	}
	check := func(step, path, address string) {
		t.Helper()
		if r.Current().Path != path || f.location() != address {
			t.Fatalf("%s: router %s, page %s", step, r.Current().Path, f.location())
		}
	}
	check("deep link", "/settings", "/app/settings")
	r.Push("/items/7")
	check("push", "/items/7", "/app/items/7")
	r.SetTitle("Seven")
	if f.doc != "Seven" {
		t.Fatalf("title %q", f.doc)
	}
	f.pos--
	s.popped()
	check("browser back", "/settings", "/app/settings")
	if f.doc != "App" {
		t.Fatalf("title %q", f.doc)
	}
	f.pos++
	s.popped()
	check("browser forward", "/items/7", "/app/items/7")
	r.Push("/items/8")
	r.Back()
	r.Back()
	f.arrive(s)
	check("two backs before the page answers", "/settings", "/app/settings")
	r.Guard = func(router.Change) bool { return false }
	f.pos++
	s.popped()
	f.arrive(s)
	check("refused", "/settings", "/app/settings")
	r.Guard = nil
	s.dead = true
	r.Push("/items/9")
	check("detached", "/items/9", "/app/settings")
}
