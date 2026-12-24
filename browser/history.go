package browser

import (
	"errors"
	"strings"

	"recursiveai.org/go/oneapp/router"
)

// ErrBasePath is matched by the error for a base path that does not start with
// one slash.
var ErrBasePath = errors.New("browser: the base path must start with a slash")

// pageHistory is what routing needs of a page: its address and its session
// history, each entry of which can carry a router entry's id and its place.
type pageHistory interface {
	location() string // path and query
	state() (id, index int, ok bool)
	push(id, index int, url string)
	replace(id, index int, url string)
	traverse(delta int)
	title() string
	setTitle(string)
}

// routerSync keeps a router and a page's history in step.
type routerSync struct {
	r     *router.Router
	h     pageHistory
	base  string // without a trailing slash
	at    int    // the place of the page's current entry
	index map[int]int
	urls  map[int]string
	// want is the entry a traversal we started is heading to; the popstate
	// events on the way are ours and are passed over.
	want      int
	fromPage  bool
	dead      bool
	pageTitle string
	unlisten  func() // takes the router listeners off
}

func attachRouter(r *router.Router, basePath string, h pageHistory) (*routerSync, error) {
	if r == nil {
		return nil, ErrNilFunc
	}
	if !strings.HasPrefix(basePath, "/") || strings.HasPrefix(basePath, "//") {
		return nil, ErrBasePath
	}
	s := &routerSync{r: r, h: h, base: strings.TrimRight(basePath, "/"),
		index: map[int]int{}, urls: map[int]string{}, pageTitle: h.title()}
	if _, n, ok := h.state(); ok {
		s.at = n
	}
	// Start on the address the page was opened with.
	if u, ok := s.local(h.location()); ok && u != r.Current().URL {
		// An address the router cannot use keeps the current screen.
		_, _ = r.Reset(u)
	}
	s.write(r.Current(), h.replace)
	s.retitle()
	moves := r.OnNavigate(s.changed)
	titles := r.OnTitle(func(string) {
		if !s.dead {
			s.retitle()
		}
	})
	s.unlisten = func() { moves(); titles() }
	return s, nil
}

// local turns a page address into an in-app URL.
func (s *routerSync) local(address string) (string, bool) {
	path, query, has := strings.Cut(address, "?")
	switch {
	case path == s.base:
		path = "/"
	case strings.HasPrefix(path, s.base+"/"):
		path = path[len(s.base):]
	default:
		return "", false
	}
	if has {
		path += "?" + query
	}
	return path, router.Valid(path)
}

func (s *routerSync) write(e router.Entry, how func(id, index int, url string)) {
	s.index[e.ID], s.urls[e.ID] = s.at, e.URL
	how(e.ID, s.at, s.base+e.URL)
}

func (s *routerSync) retitle() {
	t := s.r.Current().Title
	if t == "" {
		t = s.pageTitle
	}
	s.h.setTitle(t)
}

// changed follows a move the app made.
func (s *routerSync) changed(c router.Change) {
	if s.dead || s.fromPage {
		return
	}
	switch c.Kind {
	case router.Push:
		s.at++
		s.write(c.Entry, s.h.push)
	case router.Back, router.Forward:
		if n, ok := s.index[c.Entry.ID]; ok && n != s.at {
			delta := n - s.at
			s.at, s.want = n, c.Entry.ID
			s.h.traverse(delta)
		} else {
			s.write(c.Entry, s.h.replace)
		}
	default:
		s.write(c.Entry, s.h.replace)
	}
	s.retitle()
}

// popped follows the browser's back and forward buttons.
func (s *routerSync) popped() {
	if s.dead {
		return
	}
	id, n, ok := s.h.state()
	if s.want != 0 {
		if ok && id == s.want {
			s.want = 0
		}
		return
	}
	u, local := s.local(s.h.location())
	s.fromPage = true
	defer func() { s.fromPage = false }()
	// The address is compared too: ids start again when the page is reloaded.
	if ok && local && s.urls[id] == u && s.index[id] == n && s.holds(id) {
		if s.r.Current().ID == id || s.r.GoTo(id) {
			s.at = n
			s.retitle()
			return
		}
		// The router's guard refused: put the page back.
		cur := s.r.Current().ID
		s.at, s.want = s.index[cur], cur
		s.h.traverse(s.at - n)
		return
	}
	if !local {
		return
	}
	if ok {
		s.at = n
	}
	if _, err := s.r.Reset(u); err == nil {
		s.write(s.r.Current(), s.h.replace)
		s.retitle()
	}
}

func (s *routerSync) holds(id int) bool {
	for _, list := range [][]router.Entry{s.r.Stack(), s.r.ForwardEntries()} {
		for _, e := range list {
			if e.ID == id {
				return true
			}
		}
	}
	return false
}
