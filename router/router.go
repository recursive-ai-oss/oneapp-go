// Package router keeps an app's back stack: which screen is showing, the
// screens behind it, and the ones the person went back from. It has no window
// or browser code, so it runs the same natively and in the browser, and a test
// can drive it with no window at all.
//
//	r, err := router.New(
//		router.Route{Name: "home", Pattern: "/"},
//		router.Route{Name: "item", Pattern: "/item/{id}"},
//		router.Route{Name: "docs", Pattern: "/docs/{path...}"},
//	)
//	r.OnNavigate(func(c router.Change) { show(c.Entry) })
//	r.Push("/item/42")
//	r.Back()
//
// A URL is a path with an optional query that starts with one slash and has no
// dot segments. A URL no route matches is still a move: the entry's Name is
// empty, so the app can show a "not found" screen.
//
// A Router is not safe for concurrent use: use it from the UI goroutine.
package router

import (
	"errors"
	"fmt"
	"net/url"
	"recursiveai.org/go/oneapp/internal/listen"
	"strings"
)

var (
	// ErrURL is matched by the error for text that is not an in-app URL.
	ErrURL = errors.New("router: not a path with an optional query")
	// ErrPattern is matched by the error for a route pattern New cannot use.
	ErrPattern = errors.New("router: bad route pattern")
)

// maxURL bounds a URL, which may come from a link outside.
const maxURL = 8 << 10

// MaxEntries is the most entries a router keeps behind and including the
// current one; the oldest drop off, so links from outside cannot grow the
// stack without bound.
const MaxEntries = 256

// Route names a URL pattern. A segment "{name}" matches one segment and a
// final "{name...}" the rest of the path, as [net/http.ServeMux] writes them.
type Route struct {
	// Name is what an Entry reports for the URL.
	Name string
	// Pattern is the path pattern the URL must match.
	Pattern string
}

// Entry is one screen on the stack.
type Entry struct {
	// ID is unique for the life of the router, so a screen kept per entry keeps
	// its state.
	ID int
	// Name is the matching route's name, empty when none matches.
	Name string
	// Path is the URL without its query, and URL the whole of it.
	Path, URL string
	// Title is what SetTitle gave the entry.
	Title string
	// Params holds the values of the pattern's named segments, percent-decoded.
	// They come from untrusted text (links, address bars): check them.
	Params map[string]string
	// Query holds the query's values.
	Query url.Values
}

// Kind says how the current entry changed.
type Kind uint8

// The kinds of change.
const (
	Push Kind = iota
	Replace
	Reset
	Back
	Forward
)

// Change is one move: the new current entry and the one before it.
type Change struct {
	// Kind says how the entry changed.
	Kind Kind
	// Entry is the current entry and Previous the one before the move.
	Entry, Previous Entry
}

type pattern struct {
	name string
	segs []string
}

// Router holds the back stack and the forward entries.
type Router struct {
	routes []pattern
	// stack ends with the current entry; forward holds the entries gone back
	// from, the next one first.
	stack, forward []Entry
	nextID         int
	subs           listen.List[func(Change)]
	titled         listen.List[func(string)]
	// Guard, when set, may refuse a move by returning false.
	Guard func(Change) bool
}

// New returns a router showing "/". Routes are tried in the order given.
func New(routes ...Route) (*Router, error) {
	r := &Router{}
	for _, rt := range routes {
		if !strings.HasPrefix(rt.Pattern, "/") {
			return nil, fmt.Errorf("%w: %q must start with a slash", ErrPattern, rt.Pattern)
		}
		segs := split(rt.Pattern)
		for i, s := range segs {
			if _, ok := rest(s); ok && i != len(segs)-1 {
				return nil, fmt.Errorf("%w: %q: {name...} must be last", ErrPattern, rt.Pattern)
			}
		}
		r.routes = append(r.routes, pattern{rt.Name, segs})
	}
	e, err := r.entry("/")
	if err != nil {
		return nil, err
	}
	r.stack = []Entry{e}
	return r, nil
}

// rest reads a "{name...}" segment.
func rest(seg string) (name string, ok bool) {
	if name, ok = strings.CutPrefix(seg, "{"); !ok {
		return "", false
	}
	return strings.CutSuffix(name, "...}")
}

func split(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

// Valid reports whether u is an in-app URL: a path starting with one slash,
// with an optional query, without dot segments or control characters.
func Valid(u string) bool {
	_, _, err := parse(u)
	return err == nil
}

func parse(u string) (path string, query url.Values, err error) {
	bad := fmt.Errorf("%w: %.80q", ErrURL, u)
	if len(u) > maxURL || !strings.HasPrefix(u, "/") || strings.HasPrefix(u, "//") || strings.ContainsAny(u, "\\#") {
		return "", nil, bad
	}
	for _, c := range u {
		if c <= 0x20 || c == 0x7f {
			return "", nil, bad
		}
	}
	path, q, _ := strings.Cut(u, "?")
	for _, s := range split(path) {
		d, e := url.PathUnescape(s)
		if e != nil || d == "." || d == ".." {
			return "", nil, bad
		}
	}
	if query, err = url.ParseQuery(q); err != nil {
		return "", nil, bad
	}
	return path, query, nil
}

func (r *Router) entry(u string) (Entry, error) {
	path, q, err := parse(u)
	if err != nil {
		return Entry{}, err
	}
	r.nextID++
	e := Entry{ID: r.nextID, Path: path, URL: u, Query: q, Params: map[string]string{}}
	segs := split(path)
next:
	for _, p := range r.routes {
		params := map[string]string{}
		for i, s := range p.segs {
			if name, ok := rest(s); ok {
				tail, _ := url.PathUnescape(strings.Join(segs[min(i, len(segs)):], "/"))
				params[name] = tail
				e.Name, e.Params = p.name, params
				return e, nil
			}
			if i >= len(segs) {
				continue next
			}
			v, _ := url.PathUnescape(segs[i])
			if len(s) > 2 && s[0] == '{' && s[len(s)-1] == '}' {
				params[s[1:len(s)-1]] = v
			} else if s != v {
				continue next
			}
		}
		if len(segs) == len(p.segs) {
			e.Name, e.Params = p.name, params
			return e, nil
		}
	}
	return e, nil
}

// OnNavigate registers fn to run after every change.
// The returned function removes it.
func (r *Router) OnNavigate(fn func(Change)) (remove func()) {
	return r.subs.Add(fn)
}

// Current returns the entry shown.
func (r *Router) Current() Entry { return r.stack[len(r.stack)-1] }

// Stack returns the entries from the first to the current one.
func (r *Router) Stack() []Entry { return append([]Entry(nil), r.stack...) }

// ForwardEntries returns the entries gone back from, the next one first.
func (r *Router) ForwardEntries() []Entry { return append([]Entry(nil), r.forward...) }

// CanGoBack reports whether there is an entry behind the current one.
func (r *Router) CanGoBack() bool { return len(r.stack) > 1 }

// CanGoForward reports whether there is an entry to go forward to.
func (r *Router) CanGoForward() bool { return len(r.forward) > 0 }

// SetTitle names the current entry and runs the OnTitle functions.
func (r *Router) SetTitle(title string) {
	if r.Current().Title == title {
		return
	}
	r.stack[len(r.stack)-1].Title = title
	for f := range r.titled.All() {
		f(title)
	}
}

// OnTitle registers fn to run after SetTitle changes the current entry's title.
// The returned function removes it.
func (r *Router) OnTitle(fn func(string)) (remove func()) {
	return r.titled.Add(fn)
}

// move applies a change to the stack unless the guard refuses it.
func (r *Router) move(kind Kind, stack, forward []Entry) bool {
	c := Change{Kind: kind, Entry: stack[len(stack)-1], Previous: r.Current()}
	if r.Guard != nil && !r.Guard(c) {
		return false
	}
	r.stack, r.forward = stack, forward
	for f := range r.subs.All() {
		f(c)
	}
	return true
}

// Push opens a screen on top of the current one and drops the forward entries.
// It reports false, without an error, when u is already current or the guard
// refuses.
func (r *Router) Push(u string) (bool, error) {
	e, err := r.entry(u)
	if err != nil || u == r.Current().URL {
		return false, err
	}
	stack := append(r.Stack(), e)
	if len(stack) > MaxEntries {
		stack = stack[len(stack)-MaxEntries:]
	}
	return r.move(Push, stack, nil), nil
}

// Replace swaps the current entry; nothing is added to the stack.
func (r *Router) Replace(u string) (bool, error) {
	e, err := r.entry(u)
	if err != nil {
		return false, err
	}
	stack := r.Stack()
	stack[len(stack)-1] = e
	return r.move(Replace, stack, r.forward), nil
}

// Reset clears the stack and starts again from u.
func (r *Router) Reset(u string) (bool, error) {
	e, err := r.entry(u)
	if err != nil {
		return false, err
	}
	return r.move(Reset, []Entry{e}, nil), nil
}

// Back goes one entry back and reports whether it moved.
func (r *Router) Back() bool {
	if !r.CanGoBack() {
		return false
	}
	n := len(r.stack)
	return r.move(Back, r.Stack()[:n-1], append([]Entry{r.stack[n-1]}, r.forward...))
}

// Forward goes one entry forward and reports whether it moved.
func (r *Router) Forward() bool {
	if !r.CanGoForward() {
		return false
	}
	return r.move(Forward, append(r.Stack(), r.forward[0]), r.ForwardEntries()[1:])
}

// GoTo jumps to the entry with the id, in the stack or the forward entries.
func (r *Router) GoTo(id int) bool {
	all := append(r.Stack(), r.forward...)
	for i, e := range all {
		if e.ID != id || i == len(r.stack)-1 {
			continue
		}
		kind := Back
		if i >= len(r.stack) {
			kind = Forward
		}
		return r.move(kind, append([]Entry(nil), all[:i+1]...), append([]Entry(nil), all[i+1:]...))
	}
	return false
}

// Open takes an address from outside (an https or app-scheme link, or a path),
// checks it and pushes its path and query. A malformed address reports false
// and changes nothing.
func (r *Router) Open(link string) bool {
	u, ok := PathOf(link)
	if !ok {
		return false
	}
	moved, err := r.Push(u)
	return moved && err == nil
}

// PathOf returns the in-app URL a link names. For http and https links that is
// the path and query; for an app's own scheme, such as "notes://item/7" or
// "notes:/item/7", a host part counts as the first segment.
func PathOf(link string) (string, bool) {
	if strings.HasPrefix(link, "/") {
		return link, Valid(link)
	}
	if len(link) > maxURL {
		return "", false
	}
	p, err := url.Parse(link)
	if err != nil || p.Scheme == "" {
		return "", false
	}
	path := p.EscapedPath()
	if p.Opaque != "" {
		path = p.Opaque
	}
	if p.Scheme != "http" && p.Scheme != "https" && p.Host != "" {
		path = "/" + p.Host + path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if p.RawQuery != "" {
		path += "?" + p.RawQuery
	}
	return path, Valid(path)
}

// URL builds the address of the named route, filling its {name} segments from
// the name and value pairs in params. It reports [ErrPattern] for a route the
// router does not have, or one a parameter is missing for.
func (r *Router) URL(name string, params ...string) (string, error) {
	values := map[string]string{}
	for i := 0; i+1 < len(params); i += 2 {
		values[params[i]] = params[i+1]
	}
	for _, p := range r.routes {
		if p.name != name {
			continue
		}
		var b strings.Builder
		for _, s := range p.segs {
			if len(s) > 2 && s[0] == '{' && s[len(s)-1] == '}' {
				key, tail := strings.CutSuffix(s[1:len(s)-1], "...")
				v, ok := values[key]
				if !ok || v == "" && !tail {
					return "", fmt.Errorf("%w: %q needs %q", ErrPattern, name, key)
				}
				parts := []string{v}
				if tail {
					parts = split(v)
				}
				for _, part := range parts {
					b.WriteString("/" + url.PathEscape(part))
				}
				continue
			}
			b.WriteString("/" + s)
		}
		if b.Len() == 0 {
			return "/", nil
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("%w: no route %q", ErrPattern, name)
}
