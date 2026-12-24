package update

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneapp/internal/manifest"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Set at build time by `oneapp package` and `oneapp install` (go build -ldflags -X).
var buildAppID, buildVersion, buildURL, buildPublicKey string

// State is where the updater is.
type State string

// The states, in the order a successful update passes them.
const (
	Idle        State = "idle"
	Checking    State = "checking"
	UpToDate    State = "upToDate"
	Available   State = "available"
	Downloading State = "downloading"
	Ready       State = "ready"
	Applying    State = "applying"
	Failed      State = "failed"
)

// CompareVersions orders two versions as an updater does (Semantic Versioning
// 2.0.0, clause 11): -1 when a is older than b, 0 when they are equal and 1 when
// it is newer. A version is up to four numbers, an optional pre-release after
// "-" and build metadata after "+"; 1.0 equals 1.0.0.0.
func CompareVersions(a, b string) (int, error) { return manifest.CompareVersions(a, b) }

// Offer is a newer version a check found.
type Offer struct {
	// Version is the version offered.
	Version string
	// Notes are the release notes of the manifest.
	Notes string
	// Size is the download's length in bytes; 0 when this installation is not
	// updated by the program.
	Size int64
	// Published is when the release was published, zero when the manifest does
	// not say in RFC 3339 form.
	Published time.Time
}

// Status is a snapshot of the updater.
type Status struct {
	// AppID is the application the manifest has to name.
	AppID          string
	State          State
	CurrentVersion string
	// Kind is the installation form: "appimage", "deb", "folder",
	// "windows-folder", "msix" or "macos-app".
	Kind string
	// ManagedBy names what updates the installation when the program does not.
	ManagedBy string
	// URL is the manifest's address.
	URL string
	// HasPublicKey reports whether manifests can be checked at all.
	HasPublicKey bool
	// Progress is the download's fraction, 0 to 1.
	Progress float64
	// Offer is the newer version found, or nil.
	Offer *Offer
	// Err is why the last step failed, or nil.
	Err error
}

// Updater finds, downloads and installs newer versions of the running program.
// Its methods are safe for concurrent use; one step runs at a time and another
// started meanwhile returns ErrBusy.
type Updater struct {
	appID, current, manifestURL string
	key                         *ecdsa.PublicKey
	client                      *http.Client
	cacheDir                    string
	downgrade                   bool
	inst                        installation
	stall                       time.Duration
	restart                     func(path string) error

	mu       sync.Mutex
	busy     bool
	state    State
	progress float64
	offer    *Offer
	file     *manifest.File // the offered download for this installation
	fileURL  string
	fetched  string // the downloaded file, once checked
	lastErr  error
	onChange listen.List[func()]
	quit     func()
}

// Option configures New.
type Option func(*config)

type config struct {
	appID, current, url, key, cache string
	client                          *http.Client
	downgrade                       bool
}

// WithAppID sets the application id a manifest must name; default the build's.
func WithAppID(id string) Option { return func(c *config) { c.appID = id } }

// WithVersion sets the running version; default the build's.
func WithVersion(v string) Option { return func(c *config) { c.current = v } }

// WithURL sets the manifest's http or https address; default the build's.
func WithURL(u string) Option { return func(c *config) { c.url = u } }

// WithPublicKey sets the key manifests are checked with, as `oneapp
// update-key` prints it; default the build's.
func WithPublicKey(k string) Option { return func(c *config) { c.key = k } }

// WithHTTPClient sets the client that fetches the manifest and the download;
// default a client with the system's proxy and certificate settings.
func WithHTTPClient(h *http.Client) Option { return func(c *config) { c.client = h } }

// WithCacheDir sets where downloads are kept until applied; default
// <user cache>/<app id>/update. The folder is made private to the user.
func WithCacheDir(dir string) Option { return func(c *config) { c.cache = dir } }

// AllowDowngrade lets a manifest install an older version than the running one.
// Without it an older version is ErrDowngrade, so that a replayed old manifest
// cannot bring back a version with a known fault.
func AllowDowngrade() Option { return func(c *config) { c.downgrade = true } }

// New returns an updater for the running program. It returns ErrNotConfigured
// when there is no manifest address, version or application id (a build without
// updates), and an error matching ErrNoPublicKey when the key is unusable.
func New(opts ...Option) (*Updater, error) {
	c := config{appID: buildAppID, current: buildVersion, url: buildURL, key: buildPublicKey}
	for _, o := range opts {
		o(&c)
	}
	if c.url == "" || c.current == "" || c.appID == "" {
		return nil, ErrNotConfigured
	}
	u, err := url.Parse(c.url)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: %q is not an http or https address", ErrNotConfigured, manifest.Clip(c.url))
	}
	if _, err := manifest.Parse(c.current); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotConfigured, err)
	}
	// A build without a key is configured but trusts nothing: Check says so.
	var key *ecdsa.PublicKey
	if c.key != "" {
		if key, err = manifest.ParsePublicKey(c.key); err != nil {
			return nil, err
		}
	}
	if c.cache == "" {
		if strings.ContainsAny(c.appID, `/\`) || strings.Contains(c.appID, "..") {
			return nil, fmt.Errorf("%w: application id %q", ErrNotConfigured, manifest.Clip(c.appID))
		}
		dir, err := os.UserCacheDir()
		if err != nil {
			dir = os.TempDir()
		}
		c.cache = filepath.Join(dir, c.appID, "update")
	}
	if c.client == nil {
		c.client = &http.Client{}
	}
	return &Updater{appID: c.appID, current: c.current, manifestURL: c.url, key: key, client: c.client, cacheDir: c.cache,
		downgrade: c.downgrade, inst: detect(), stall: time.Minute, restart: restartAfterExit, state: Idle}, nil
}

// Status returns where the updater is.
func (u *Updater) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := Status{AppID: u.appID, State: u.state, CurrentVersion: u.current, Kind: u.inst.kind, ManagedBy: u.inst.managedBy, URL: u.manifestURL,
		HasPublicKey: u.key != nil, Progress: u.progress, Err: u.lastErr}
	if u.offer != nil {
		o := *u.offer
		s.Offer = &o
	}
	return s
}

// OnChange registers fn to run after the state or the progress changes. It is
// called on whichever goroutine made progress; a user interface posts to its
// own (oneapp.App.Post).
// The returned function removes it.
func (u *Updater) OnChange(fn func()) (remove func()) {
	return u.onChange.Add(fn)
}

// OnRestart sets the function that ends the program once Apply has started the
// new version, which waits for this process to end before it runs.
// oneapp.WithUpdater sets it to the app's Quit.
func (u *Updater) OnRestart(quit func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.quit = quit
}

func (u *Updater) changed(set func()) {
	u.mu.Lock()
	set()
	u.mu.Unlock()
	for f := range u.onChange.All() {
		f()
	}
}

func (u *Updater) begin() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy {
		return ErrBusy
	}
	u.busy = true
	return nil
}

// release lets the next step start after one that had nothing to do.
func (u *Updater) release() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.busy = false
}

// end records a step's outcome and lets the next one start.
func (u *Updater) end(next State, err error) {
	u.changed(func() {
		u.busy, u.lastErr, u.state = false, err, next
		if err != nil {
			u.state = Failed
		}
	})
}

// Check reads the manifest and returns the newer version it offers, or nil when
// the running version is the newest.
func (u *Updater) Check(ctx context.Context) (*Offer, error) {
	if err := u.begin(); err != nil {
		return nil, err
	}
	u.changed(func() { u.state, u.lastErr, u.offer, u.file, u.fetched, u.progress = Checking, nil, nil, nil, "", 0 })
	offer, file, fileURL, err := u.check(ctx)
	next := UpToDate
	if offer != nil {
		next = Available
		u.changed(func() { u.offer, u.file, u.fileURL = offer, file, fileURL })
	}
	u.end(next, err)
	if offer == nil {
		return nil, err
	}
	o := *offer
	return &o, nil
}

func (u *Updater) check(ctx context.Context) (*Offer, *manifest.File, string, error) {
	ctx, cancel := context.WithTimeout(ctx, u.stall)
	defer cancel()
	if u.key == nil {
		return nil, nil, "", ErrNoPublicKey
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.manifestURL, nil)
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	req.Header.Set("Cache-Control", "no-cache")
	res, err := u.client.Do(req)
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, "", fmt.Errorf("%w: the manifest request answered %s", ErrNetwork, res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, manifest.MaxSize+1))
	if err != nil {
		return nil, nil, "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	r, err := manifest.ParseManifest(data, u.key)
	if err != nil {
		return nil, nil, "", err
	}
	if r.App != u.appID {
		return nil, nil, "", fmt.Errorf("%w: %q", ErrWrongApp, manifest.Clip(r.App))
	}
	cur, err := manifest.Parse(u.current)
	if err != nil {
		return nil, nil, "", err
	}
	offered, err := manifest.Parse(r.Version)
	if err != nil {
		return nil, nil, "", err
	}
	switch c := offered.Compare(cur); {
	case c == 0:
		return nil, nil, "", nil
	case c < 0 && !u.downgrade:
		return nil, nil, "", fmt.Errorf("%w: %s is older than %s", ErrDowngrade, r.Version, u.current)
	}
	if r.MinimumVersion != "" {
		oldest, err := manifest.Parse(r.MinimumVersion)
		if err != nil {
			return nil, nil, "", err
		}
		if cur.Compare(oldest) < 0 {
			return nil, nil, "", fmt.Errorf("%w (it needs %s or later)", ErrBelowMinimum, r.MinimumVersion)
		}
	}
	offer := &Offer{Version: r.Version, Notes: r.Notes}
	// A date the manifest writes some other way is left unset.
	offer.Published, _ = time.Parse(time.RFC3339, r.Published)
	if u.inst.managedBy != "" {
		return offer, nil, "", nil
	}
	for _, f := range r.Files {
		if f.Target != u.inst.kind || f.Arch != archName(runtime.GOARCH) {
			continue
		}
		base, err := url.Parse(u.manifestURL)
		if err != nil {
			return nil, nil, "", err
		}
		ref, err := base.Parse(f.URL)
		if err != nil || (ref.Scheme != "http" && ref.Scheme != "https") {
			return nil, nil, "", fmt.Errorf("%w: file url %q", ErrBadManifest, manifest.Clip(f.URL))
		}
		offer.Size = f.Size
		found := f
		return offer, &found, ref.String(), nil
	}
	return nil, nil, "", fmt.Errorf("%w (%s %s)", ErrNoFile, u.inst.kind, archName(runtime.GOARCH))
}

func archName(goarch string) string {
	if goarch == "amd64" {
		return "x64"
	}
	return goarch
}

// applicable reports why this installation cannot be updated by the program.
func (u *Updater) applicable() error {
	switch {
	case u.inst.managedBy != "":
		return fmt.Errorf("%w (%s)", ErrManagedElsewhere, u.inst.managedBy)
	case u.inst.path == "":
		return fmt.Errorf("%w (%s)", ErrUnsupported, u.inst.kind)
	}
	return nil
}

// Download fetches the offered version and checks its size and SHA-256. An
// interrupted download continues where it stopped.
func (u *Updater) Download(ctx context.Context) error {
	if err := u.begin(); err != nil {
		return err
	}
	u.mu.Lock()
	offer, file, fileURL := u.offer, u.file, u.fileURL
	u.mu.Unlock()
	if offer == nil {
		u.release()
		return ErrNotReady
	}
	err := u.applicable()
	if err == nil && file == nil {
		err = ErrNoFile
	}
	if err != nil {
		u.end(Available, err)
		return err
	}
	u.changed(func() { u.state, u.lastErr, u.progress = Downloading, nil, 0 })
	path, err := u.fetch(ctx, fileURL, file)
	if err == nil {
		u.changed(func() { u.fetched, u.progress = path, 1 })
	}
	u.end(Ready, err)
	return err
}

func (u *Updater) fetch(ctx context.Context, from string, f *manifest.File) (string, error) {
	if err := os.MkdirAll(u.cacheDir, 0o700); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInstall, err)
	}
	// The name comes from the digest, never from the address.
	sum := strings.ToLower(f.SHA256)
	done := filepath.Join(u.cacheDir, sum)
	if verifyFile(done, f) == nil {
		return done, nil
	}
	part := done + ".part"
	var have int64
	if st, err := os.Lstat(part); err == nil {
		if !st.Mode().IsRegular() || st.Size() >= f.Size {
			os.Remove(part)
		} else {
			have = st.Size()
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// A server that stops sending must not hold the updater for ever.
	idle := time.AfterFunc(u.stall, cancel)
	defer idle.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	res, err := u.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %w: %v", ErrDownloadFailed, ErrNetwork, err)
	}
	defer res.Body.Close()
	flags := os.O_WRONLY | os.O_CREATE
	switch {
	// RFC 9110 14.4: a partial answer says which bytes it holds.
	case res.StatusCode == http.StatusPartialContent && have > 0 && strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
		flags |= os.O_APPEND
	case res.StatusCode == http.StatusOK:
		flags, have = flags|os.O_TRUNC, 0
	default:
		if have > 0 {
			os.Remove(part) // start afresh next time
		}
		return "", fmt.Errorf("%w: %w: the request answered %s", ErrDownloadFailed, ErrNetwork, res.Status)
	}
	out, err := os.OpenFile(part, flags, 0o600)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInstall, err)
	}
	defer out.Close()
	w := &progressWriter{w: out, done: have, total: f.Size, report: func(p float64) {
		u.changed(func() { u.progress = p })
	}, alive: func() { idle.Reset(u.stall) }}
	n, err := io.Copy(w, io.LimitReader(res.Body, f.Size-have+1))
	if err != nil {
		// The part stays, for the next try to continue.
		return "", fmt.Errorf("%w: %w: stopped after %d of %d bytes: %v", ErrDownloadFailed, ErrNetwork, have+n, f.Size, err)
	}
	if have+n < f.Size {
		// The server ended the file cleanly: what it serves is not what the
		// manifest signed.
		out.Close()
		os.Remove(part)
		return "", fmt.Errorf("%w: %d bytes, not %d", ErrDownloadMismatch, have+n, f.Size)
	}
	if err := out.Close(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInstall, err)
	}
	if err := verifyFile(part, f); err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, done); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInstall, err)
	}
	return done, nil
}

type progressWriter struct {
	w           io.Writer
	done, total int64
	shown       int64
	report      func(float64)
	alive       func()
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	p.alive()
	// At most a hundred reports, however small the reads.
	if step := p.done * 100 / p.total; step != p.shown {
		p.shown = step
		p.report(min(float64(p.done)/float64(p.total), 1))
	}
	return n, err
}

// copyVerified copies from to w and checks what was written against f.
func copyVerified(w io.Writer, from string, f *manifest.File) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(in, f.Size+1))
	if err != nil {
		return err
	}
	if n != f.Size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), f.SHA256) {
		return ErrDownloadMismatch
	}
	return nil
}

func verifyFile(path string, f *manifest.File) error { return copyVerified(io.Discard, path, f) }

// Apply puts the downloaded version in place of the installed one and ends the
// program (see OnRestart); the new version starts once this process has ended.
// The bytes written are checked against the manifest again as they are written,
// and the installed file is replaced in one rename, so a failure leaves the old
// version whole.
func (u *Updater) Apply(ctx context.Context) error {
	if err := u.begin(); err != nil {
		return err
	}
	u.mu.Lock()
	offer, fetched, file, quit := u.offer, u.fetched, u.file, u.quit
	u.mu.Unlock()
	// An installation someone else updates says so, downloaded or not.
	if offer != nil && u.inst.managedBy != "" {
		err := u.applicable()
		u.end(Available, err)
		return err
	}
	if fetched == "" || file == nil {
		u.release()
		return ErrNotReady
	}
	err := u.applicable()
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		u.end(Ready, err)
		return err
	}
	u.changed(func() { u.state, u.lastErr = Applying, nil })
	start, err := u.inst.apply(u.appID, u.offeredVersion(), fetched, file)
	if err == nil {
		os.Remove(fetched)
		// With no program to start, the system starts the new version itself.
		if start != "" {
			if rerr := u.restart(start); rerr != nil {
				err = fmt.Errorf("%w: the new version is installed but could not be started: %v", ErrInstall, rerr)
			}
		}
	}
	if err != nil {
		if errors.Is(err, ErrDownloadMismatch) {
			os.Remove(fetched)
			u.changed(func() { u.fetched = "" })
		}
		u.end(Ready, err)
		return err
	}
	// The updater stays busy: the program is ending.
	if quit != nil {
		quit()
	}
	return nil
}

func (u *Updater) offeredVersion() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.offer == nil {
		return ""
	}
	return u.offer.Version
}

// Schedule checks now and then every interval (at least a minute) until ctx
// ends. Failures are reported through Status.
func (u *Updater) Schedule(ctx context.Context, every time.Duration) {
	every = max(every, time.Minute)
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			switch u.Status().State {
			case Idle, UpToDate, Failed, Available:
				u.Check(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}
