package oneapp

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/listen"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui/dom"

	"recursiveai.org/go/oneapp/router"
)

// integrationConfig holds the options for how the app meets the rest of the
// system: its router, links, stored state and crash reports.
type integrationConfig struct {
	router       *router.Router
	schemes      []string
	stateDir     string
	crashDir     string
	noCrashFiles bool
	opener       func(address string) error
	visited      bool
	keepLinks    bool
}

// integration is the matching state of a running app.
type integration struct {
	onURL        listen.List[func(string)]
	onLink       listen.List[func(*LinkActivation)]
	onLinkFailed listen.List[func(address string, err error)]
	// What a headless app was asked to open, in order.
	openedURLs  []string
	openedFiles []openedFile
	visited     []string

	services services
	faults   faults
}

// WithRouter gives a window a router, connected to the system's ways back
// (Alt+Left and Alt+Right, the mouse's side buttons); links that open the app
// go to the main window's. A window has no router unless given one: pass the
// same router to two windows to share its stack between them.
func WithRouter(r *router.Router) WindowOption {
	return windowOption(func(c *config) { c.integration.router = r })
}

// WithURLSchemes names the app's own URL schemes, such as "notes". A link with
// one of them on the command line, or handed over by a later launch of a
// single-instance app, reaches OnURLOpened. Registering the scheme with the
// system is the installer's part.
func WithURLSchemes(schemes ...string) Option {
	// The web, file and mail addresses belong to the programs a person chose
	// for them, so no app takes them.
	schemes = slices.DeleteFunc(slices.Clone(schemes), func(s string) bool {
		switch strings.ToLower(s) {
		case "http", "https", "file", "mailto":
			return true
		}
		return false
	})
	return appOption(func(c *config) { c.integration.schemes = append(c.integration.schemes, schemes...) })
}

// WithStateDir sets the folder for the app's own files (crash reports,
// downloaded updates). The default is a folder named after the app id in the
// user's state directory.
func WithStateDir(dir string) Option {
	return appOption(func(c *config) { c.integration.stateDir = dir })
}

// WithURLOpener replaces the system's handler for web, mail and telephone
// addresses the app opens.
func WithURLOpener(open func(address string) error) Option {
	return appOption(func(c *config) { c.integration.opener = open })
}

// WithVisitedLinks makes links the person followed match :visited. The history
// lasts as long as the app. Off by default.
func WithVisitedLinks(on bool) Option {
	return appOption(func(c *config) { c.integration.visited = on })
}

// Router returns the window's router, nil when it has none. It must be used on
// the UI goroutine.
func (w *Window) Router() *router.Router { return w.spec.integration.router }

// SetRouter gives the window a router as [WithRouter] does, for an app that
// makes one after it started; nil takes it away. It must be used on the UI
// goroutine.
func (w *Window) SetRouter(r *router.Router) { w.spec.integration.router = r }

// mainRouter is the router links that open the app go to.
func (a *App) mainRouter() *router.Router {
	for _, w := range a.windows {
		if w.primary {
			return w.Router()
		}
	}
	return a.cfg.integration.router
}

// StateDir returns the folder for the app's own files. It is not created.
func (a *App) StateDir() string {
	if d := a.cfg.integration.stateDir; d != "" {
		return d
	}
	base := os.Getenv("XDG_STATE_HOME")
	if runtime.GOOS != "linux" || !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		switch runtime.GOOS {
		case "linux":
			base = filepath.Join(home, ".local", "state")
		case "windows":
			if base, err = os.UserCacheDir(); err != nil {
				return ""
			}
		default:
			if base, err = os.UserConfigDir(); err != nil {
				return ""
			}
		}
	}
	name := filepath.Base(filepath.Clean("/" + a.cfg.ID))
	return filepath.Join(base, name)
}

// ---- links that open the app ----

const maxLinkLength = 8 << 10

// OnURLOpened registers fn to run on the UI goroutine when a link opens the
// app (see DeliverURL). The text is untrusted: check what it asks for.
// The returned function removes it.
func (a *App) OnURLOpened(fn func(address string)) (remove func()) {
	return a.ext.onURL.Add(fn)
}

// DeliverURL hands the app a link as the system would: the main window's
// router, when it has one, opens it, then the OnURLOpened functions run, on the UI goroutine.
// It reports false, and drops the text, when it has no scheme, holds a control
// character or is over 8 KiB. It may be called from any goroutine.
func (a *App) DeliverURL(address string) bool {
	if !isLink(address) {
		return false
	}
	return a.Post(func() {
		if r := a.mainRouter(); r != nil {
			r.Open(address)
		}
		for f := range a.ext.onURL.All() {
			f(address)
		}
	})
}

func isLink(s string) bool {
	if len(s) > maxLinkLength || strings.ContainsFunc(s, unicode.IsControl) {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && len(u.Scheme) > 1
}

// deliverArgs delivers the arguments that are links with one of the app's
// schemes.
func (a *App) deliverArgs(args []string) {
	for _, arg := range args {
		scheme, _, ok := strings.Cut(arg, ":")
		for _, s := range a.cfg.integration.schemes {
			if ok && strings.EqualFold(scheme, s) {
				a.DeliverURL(arg)
			}
		}
	}
}

// ---- opening addresses and files ----

// openedFile is one request a headless app recorded instead of passing it to
// the desktop.
type openedFile struct {
	// Action is "open" or "reveal".
	Action string `json:"action"`
	Path   string `json:"path"`
}

// openedFiles returns what a headless app was asked to open or reveal.
func (a *App) openedFiles() (out []openedFile) {
	a.record(func() { out = append([]openedFile{}, a.ext.openedFiles...) })
	return out
}

// openedURLs returns the addresses a headless app was asked to open, oldest
// first.
func (a *App) openedURLs() (out []string) {
	a.record(func() { out = append([]string{}, a.ext.openedURLs...) })
	return out
}

// OpenURL opens an address in the program the person chose for it, the
// browser for a web page; a file: address is opened as [App.OpenPath] does.
// done, which may be nil, runs on the UI goroutine with nil once the system
// took the address, or with why not: an address that is not an absolute http,
// https, mailto or tel address is refused.
//
// Call it on the UI goroutine; from another, post the call and wait for done
// on a channel, as the example does. done is not called if the app ends before
// the answer comes, so wait on [App.Context] too.
func (a *App) OpenURL(address string, done func(error)) {
	if u, err := url.Parse(address); err == nil && strings.EqualFold(u.Scheme, "file") {
		a.OpenPath(filepath.FromSlash(u.Path), done)
		return
	}
	invalid := shell.ValidateURL(address)
	open := a.cfg.integration.opener
	laterErr(a, invalid != nil || open != nil || a.simulatedServices(), func(ctx context.Context) error {
		switch {
		case invalid != nil:
			return invalid
		case open != nil:
			return open(address)
		case a.simulatedServices():
			a.record(func() { a.ext.openedURLs = append(a.ext.openedURLs, address) })
			return nil
		}
		return a.systemOpenURL(ctx, address)
	}, done)
}

// OpenPath opens a file or folder with its default program. done, which may be
// nil, runs on the UI goroutine with nil or why not; a path that does not
// exist matches fs.ErrNotExist.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) OpenPath(path string, done func(error)) { a.openFile("open", path, done) }

// RevealPath shows a file or folder in the system's file manager, selected
// where it can be. done is as for [App.OpenPath].
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) RevealPath(path string, done func(error)) { a.openFile("reveal", path, done) }

func (a *App) openFile(action, path string, done func(error)) {
	abs, invalid := filepath.Abs(path)
	if invalid == nil {
		_, invalid = os.Stat(abs)
	}
	laterErr(a, invalid != nil || a.cfg.Headless, func(ctx context.Context) error {
		switch {
		case invalid != nil:
			return invalid
		case a.cfg.Headless:
			a.record(func() { a.ext.openedFiles = append(a.ext.openedFiles, openedFile{action, abs}) })
			return nil
		}
		return a.systemOpenPath(ctx, action, abs)
	}, done)
}

// record changes the stand-ins' lists, from any goroutine.
func (a *App) record(fn func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fn()
}

// ---- links in pages ----

// LinkKind says what a followed link points at.
type LinkKind uint8

// The kinds of link.
const (
	// LinkExternal is a web, mail or telephone address; by default the system
	// opens it.
	LinkExternal LinkKind = iota
	// LinkFragment points into the page; by default the page scrolls there.
	LinkFragment
	// LinkOther is anything else, such as a path the app routes itself; nothing
	// happens by default.
	LinkOther
)

var linkKinds = [...]string{"external", "fragment", "other"}

// String returns "external", "fragment" or "other".
func (k LinkKind) String() string { return linkKinds[k] }

// LinkActivation is a link the person followed: a click, or Enter on a focused
// link, that no listener cancelled.
type LinkActivation struct {
	// Window is where the link was followed.
	Window *Window
	// Kind says what the link points at.
	Kind LinkKind
	// Href is the attribute as written; URL is it resolved against the page's
	// base address.
	Href, URL string
	// Target is the link's target attribute, empty when it has none, and
	// Fragment the part after "#" of a link into this page.
	Target, Fragment string
	// Handled, set by a function, skips the default.
	Handled bool
}

// OnLinkActivated registers fn to run on the UI goroutine for every followed
// link, before its default.
// The returned function removes it.
func (a *App) OnLinkActivated(fn func(*LinkActivation)) (remove func()) {
	return a.ext.onLink.Add(fn)
}

// OnLinkOpenFailed registers fn to run on the UI goroutine when the system
// could not open a followed link.
// The returned function removes it.
func (a *App) OnLinkOpenFailed(fn func(address string, err error)) (remove func()) {
	return a.ext.onLinkFailed.Add(fn)
}

// OnLinkActivated registers fn to run for the links followed in this window,
// before the functions of [App.OnLinkActivated].
// The returned function removes it.
func (w *Window) OnLinkActivated(fn func(*LinkActivation)) (remove func()) {
	return w.onLink.Add(fn)
}

// WithOpenLinks says whether followed web, mail and telephone links are handed
// to the system. On by default; off, the link functions still hear of them.
func WithOpenLinks(on bool) Option {
	return appOption(func(c *config) { c.integration.keepLinks = !on })
}

// watch records the events whose defaults are the app's, to be acted on once
// their dispatch has finished.
func (w *Window) watch() {
	w.doc.Page().SetEventObserver(func(e *onerender.Event) {
		if e.Type == "click" || e.Type == "keydown" && (e.Key == "Enter" || e.Key == "ArrowLeft" || e.Key == "ArrowRight" || e.Key == "[" || e.Key == "]") {
			d := pendingDefault{event: e}
			if e.Type == "click" {
				// The link is the one the click was at, whatever its listeners
				// then do to the tree (DOM Standard section 2.9).
				d.link = w.linkAt(e.Target)
			}
			w.pending = append(w.pending, d)
		}
	})
}

// defaults runs what the recorded events do when no listener cancelled them.
func (w *Window) defaults() {
	for n := 0; len(w.pending) > 0 && n < 64 && !w.closed; n++ {
		e, link := w.pending[0].event, w.pending[0].link
		w.pending = w.pending[1:]
		if e.DefaultPrevented {
			continue
		}
		switch {
		case e.Type == "click" && (e.Button == 0):
			w.followLink(e.Target, link)
		case e.Key == "Enter" && e.Modifiers == 0:
			// Enter on a focused link is a click on it.
			if w.linkAt(e.Target) != nil {
				w.fail(w.doc.Guard(func() { w.doc.Page().Activate(e.Target) }))
				w.doc.MarkDirty()
			}
		case e.Type == "keydown":
			if r := w.Router(); r != nil {
				switch historyKey(e.Key, e.Modifiers, runtime.GOOS == "darwin") {
				case -1:
					r.Back()
				case 1:
					r.Forward()
				}
			}
		}
	}
	w.pending = w.pending[:0]
}

func (w *Window) fail(err error) {
	if err != nil {
		w.errs = append(w.errs, err)
	}
}

// historyKey reads the keys that move through the router's stack: -1 for back,
// 1 for forward, 0 for neither. They are Alt and an arrow, and on macOS
// Command and a bracket.
func historyKey(key string, mods onerender.Modifiers, mac bool) int {
	want, back, forward := onerender.ModAlt, "ArrowLeft", "ArrowRight"
	if mac {
		want, back, forward = onerender.ModMeta, "[", "]"
	}
	switch {
	case mods != want:
		return 0
	case key == back:
		return -1
	case key == forward:
		return 1
	}
	return 0
}

// pendingDefault is an event whose default is the app's to carry out.
type pendingDefault struct {
	event *onerender.Event
	// link is the link a click was at when it was dispatched.
	link *dom.Node
}

// linkAt returns the link the element is, or is inside, or nil.
func (w *Window) linkAt(target onerender.NodeID) *dom.Node {
	for n := w.doc.Ref().Node(w.doc.NodeOf(target)); n != nil; n = n.Parent() {
		if tag := n.Tag(); tag == "a" || tag == "area" {
			if _, ok := n.Attributes()["href"]; ok {
				return n
			}
		}
	}
	return nil
}

// followLink does what following a hyperlink does (HTML Standard section
// 4.6, following hyperlinks). The href is read now, after the listeners; an a
// element they removed is still followed, an area element is not.
func (w *Window) followLink(target onerender.NodeID, link *dom.Node) {
	if link == nil || link.Tag() == "area" && w.doc.Ref().Node(link.ID()) != link {
		return
	}
	href, ok := link.Attributes()["href"]
	if !ok || len(href) > maxLinkLength {
		return
	}
	a := w.app
	l := &LinkActivation{Window: w, Href: href, URL: strings.TrimSpace(href), Kind: LinkOther}
	ref, err := url.Parse(l.URL)
	if err != nil {
		return
	}
	base, err := url.Parse(w.spec.BaseURL)
	if w.spec.BaseURL != "" && err == nil {
		l.URL = base.ResolveReference(ref).String()
	}
	fragment, isFragment := "", false
	if rest, ok := strings.CutPrefix(strings.TrimSpace(href), "#"); ok {
		fragment, isFragment = rest, true
	} else if w.spec.BaseURL != "" && ref.Fragment != "" {
		doc, _, _ := strings.Cut(l.URL, "#")
		if page, _, _ := strings.Cut(w.spec.BaseURL, "#"); doc == page {
			fragment, isFragment = ref.EscapedFragment(), true
		}
	}
	switch {
	case isFragment:
		l.Kind = LinkFragment
	case shell.ValidateURL(l.URL) == nil:
		l.Kind = LinkExternal
	}
	if n := w.domNode(target); n != nil {
		for ; n != nil; n = n.Parent() {
			if v, ok := attrOf(n, "target"); ok {
				l.Target = v
				break
			}
			if tag := n.Tag(); tag == "a" || tag == "area" {
				break
			}
		}
	}
	if isFragment {
		l.Fragment = fragment
	}
	for f := range w.onLink.All() {
		f(l)
	}
	for f := range a.ext.onLink.All() {
		f(l)
	}
	// A browser remembers every link it follows, whoever does the following.
	if u, err := url.Parse(l.URL); err == nil && u.IsAbs() {
		a.noteVisited(l.URL)
	}
	if l.Handled {
		return
	}
	switch l.Kind {
	case LinkFragment:
		w.scrollToFragment(fragment)
	case LinkExternal:
		if a.cfg.integration.keepLinks {
			return
		}
		a.OpenURL(l.URL, a.reportOpen(l.URL))
	}
}

// reportOpen tells the app's listeners about a link that could not be opened.
func (a *App) reportOpen(address string) func(error) {
	return func(err error) {
		// Dismissing the program chooser is the person's choice, not a failure.
		if err != nil && !errors.Is(err, shell.ErrCanceled) && !errors.Is(err, context.Canceled) {
			for f := range a.ext.onLinkFailed.All() {
				f(address, err)
			}
		}
	}
}

func (a *App) noteVisited(address string) {
	if a.cfg.integration.visited {
		a.AddVisitedLink(address)
	}
}

func (w *Window) scrollToFragment(fragment string) {
	p := w.doc.Page()
	if s, err := url.PathUnescape(fragment); err == nil {
		fragment = s
	}
	found := p.NavigateToFragment(fragment)
	if found {
		if n, ok := w.doc.Find(`[id="` + cssString(fragment) + `"], a[name="` + cssString(fragment) + `"]`); ok {
			id := w.doc.PageID(n)
			// A target that takes focus gets it; else nothing has focus and Tab
			// continues from the target.
			if !p.Focus(id, onerender.FocusOptions{}) {
				p.Blur()
				p.SetNavigationStart(id)
			}
		}
	} else if fragment == "" || strings.EqualFold(fragment, "top") {
		p.SetScroll(0, 0)
	}
	w.doc.MarkDirty()
}

func cssString(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\a `).Replace(s)
}

// ---- the system's ways back ----

// sideButton moves the router for the mouse's Back and Forward buttons and
// reports whether it took the event.
func (w *Window) sideButton(e event.PointerButton) bool {
	r := w.Router()
	if r == nil || e.Button != event.ButtonBack && e.Button != event.ButtonForward {
		return false
	}
	if e.Down {
		if e.Button == event.ButtonBack {
			r.Back()
		} else {
			r.Forward()
		}
	}
	return true
}

// SystemBack does what the system's back gesture does: an open dialog, menu or
// popover closes first, then the router goes back, and at the bottom of the
// stack the window closes. It reports whether the router moved.
func (w *Window) SystemBack() bool {
	if w.doc.Page().RequestClose() {
		w.doc.MarkDirty()
		return false
	}
	if r := w.Router(); r != nil && r.Back() {
		return true
	}
	w.Close()
	return false
}

// URLSchemes returns the schemes the app takes links for.
func (a *App) URLSchemes() []string { return slices.Clone(a.cfg.integration.schemes) }
