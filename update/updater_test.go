package update

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/internal/manifest"
)

func testKey(t testing.TB) (*ecdsa.PrivateKey, string) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k, base64.StdEncoding.EncodeToString(der)
}

func release(version string, data []byte) *manifest.Release {
	sum := sha256.Sum256(data)
	return &manifest.Release{App: "org.example.app", Version: version, Files: []manifest.File{
		{Target: "appimage", Arch: archName(runtime.GOARCH), URL: "app.bin", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}}}
}

type fixture struct {
	manifest, file []byte
	ranges         []string
	target         string
	u              *Updater
	started        []string
	quit           bool
}

// newFixture serves r signed with a fresh key to an updater running version
// 1.0.0 as an AppImage that holds "old".
func newFixture(t *testing.T, r *manifest.Release, file []byte, opts ...Option) *fixture {
	key, pub := testKey(t)
	m, err := manifest.SignManifest(r, key)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{manifest: m, file: file}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Path == "/update.json" {
			w.Write(f.manifest)
			return
		}
		f.ranges = append(f.ranges, q.Header.Get("Range"))
		http.ServeContent(w, q, "app.bin", time.Time{}, strings.NewReader(string(f.file)))
	}))
	t.Cleanup(s.Close)
	dir := t.TempDir()
	f.target = filepath.Join(dir, "App.AppImage")
	if err := os.WriteFile(f.target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.u, err = New(append([]Option{WithAppID("org.example.app"), WithVersion("1.0.0"), WithURL(s.URL + "/update.json"), WithPublicKey(pub), WithCacheDir(filepath.Join(dir, "cache"))}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	f.u.inst = installation{kind: "appimage", path: f.target}
	f.u.restart = func(p string) error { f.started = append(f.started, p); return nil }
	f.u.OnRestart(func() { f.quit = true })
	return f
}

func read(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdate(t *testing.T) {
	data := []byte(strings.Repeat("new version ", 10000))
	f := newFixture(t, release("2.0.0", data), data)
	ctx := context.Background()
	if err := f.u.Apply(ctx); !errors.Is(err, ErrNotReady) {
		t.Fatalf("apply before anything: %v", err)
	}
	offer, err := f.u.Check(ctx)
	if err != nil || offer == nil || offer.Version != "2.0.0" || offer.Size != int64(len(data)) {
		t.Fatalf("check: %v %v", offer, err)
	}
	if err := f.u.Download(ctx); err != nil {
		t.Fatal(err)
	}
	if s := f.u.Status(); s.State != Ready || s.Progress != 1 {
		t.Fatalf("status %+v", s)
	}
	if err := f.u.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if read(t, f.target) != string(data) || !f.quit || !slices.Equal(f.started, []string{f.target}) {
		t.Fatalf("not applied: quit %v started %v", f.quit, f.started)
	}
	if st, _ := os.Stat(f.target); runtime.GOOS != "windows" && st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("mode %v", st.Mode())
	}
}

func TestCorruptDownload(t *testing.T) {
	data := []byte("the new version")
	bad := slices.Clone(data)
	bad[3] ^= 0x5a
	f := newFixture(t, release("2.0.0", data), bad)
	f.u.Check(context.Background())
	err := f.u.Download(context.Background())
	if !errors.Is(err, ErrDownloadMismatch) || code(f.u.Status().Err) != "DownloadMismatch" || f.u.Status().State != Failed {
		t.Fatalf("%v %+v", err, f.u.Status())
	}
	if left, _ := os.ReadDir(f.u.cacheDir); len(left) != 0 || read(t, f.target) != "old" {
		t.Fatalf("left %v", left)
	}
}

// A file changed after it was checked is not installed.
func TestApplyChecksAgain(t *testing.T) {
	data := []byte("the new version")
	f := newFixture(t, release("2.0.0", data), data)
	f.u.Check(context.Background())
	if err := f.u.Download(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.u.fetched, []byte("THE NEW VERSION"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := f.u.Apply(context.Background())
	if !errors.Is(err, ErrDownloadMismatch) || !errors.Is(err, ErrInstall) || read(t, f.target) != "old" || f.quit {
		t.Fatalf("%v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(f.target), ".update-*")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestResume(t *testing.T) {
	data := []byte("0123456789abcdef")
	r := release("2.0.0", data)
	f := newFixture(t, r, data)
	os.MkdirAll(f.u.cacheDir, 0o700)
	os.WriteFile(filepath.Join(f.u.cacheDir, r.Files[0].SHA256+".part"), data[:6], 0o600)
	f.u.Check(context.Background())
	if err := f.u.Download(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.ranges, []string{"bytes=6-"}) || read(t, f.u.fetched) != string(data) {
		t.Fatalf("ranges %q", f.ranges)
	}
}

func TestRefused(t *testing.T) {
	data := []byte("x")
	with := func(edit func(r *manifest.Release)) *manifest.Release { r := release("2.0.0", data); edit(r); return r }
	for _, c := range []struct {
		name string
		r    *manifest.Release
		want error
	}{
		{"older", release("0.9.0", data), ErrDowngrade},
		{"pre-release of the running version", release("1.0.0-rc.1", data), ErrDowngrade},
		{"other app", with(func(r *manifest.Release) { r.App = "org.example.other" }), ErrWrongApp},
		{"minimum", with(func(r *manifest.Release) { r.MinimumVersion = "1.5" }), ErrBelowMinimum},
		{"other processor", with(func(r *manifest.Release) { r.Files[0].Arch = "mips" }), ErrNoFile},
	} {
		f := newFixture(t, c.r, data)
		if _, err := f.u.Check(context.Background()); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		if err := f.u.Download(context.Background()); !errors.Is(err, ErrNotReady) {
			t.Errorf("%s: download after refusal: %v", c.name, err)
		}
	}
	f := newFixture(t, release("1.0", data), data)
	if o, err := f.u.Check(context.Background()); o != nil || err != nil || f.u.Status().State != UpToDate {
		t.Errorf("same version: %v %v", o, err)
	}
	f = newFixture(t, release("0.9.0", data), data, AllowDowngrade())
	if o, err := f.u.Check(context.Background()); o == nil || err != nil {
		t.Errorf("asked downgrade: %v %v", o, err)
	}
}

func TestDetect(t *testing.T) {
	dir := t.TempDir()
	img := filepath.Join(dir, "App.AppImage")
	os.WriteFile(img, nil, 0o755)
	if runtime.GOOS == "windows" {
		t.Skip("POSIX paths")
	}
	if got := detectFrom("linux", dir+"/mount/usr/bin/app", img, dir+"/mount"); got.kind != "appimage" || got.path == "" {
		t.Errorf("inside: %+v", got)
	}
	// Started by some other AppImage, whose variables it inherited.
	if got := detectFrom("linux", "/opt/app/app", img, dir+"/mount"); got.kind != "folder" || got.path != "" {
		t.Errorf("outside: %+v", got)
	}
	if got := detectFrom("linux", "/usr/lib/app/app", "", ""); got.kind != "deb" || got.managedBy == "" {
		t.Errorf("deb: %+v", got)
	}
}

// A program inside an application bundle updates the bundle; a bare program on
// macOS has nothing to replace.
func TestDetectMacBundle(t *testing.T) {
	if got := detectFrom("darwin", "/Users/a/Applications/My App.app/Contents/MacOS/app", "", ""); got.kind != "macos-app" || got.path != "/Users/a/Applications/My App.app" {
		t.Errorf("bundle: %+v", got)
	}
	if got := detectFrom("darwin", "/usr/local/bin/app", "", ""); got.kind != "folder" || got.path != "" {
		t.Errorf("bare program: %+v", got)
	}
}

// A server that ends the file early, cleanly, serves something other than what
// was signed: nothing is kept to continue from.
func TestShortFileIsAMismatch(t *testing.T) {
	data := []byte("the new version")
	f := newFixture(t, release("2.0.0", data), data[:5])
	f.u.Check(context.Background())
	if err := f.u.Download(context.Background()); !errors.Is(err, ErrDownloadMismatch) {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(f.u.cacheDir); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

func TestManagedElsewhereAndNoKey(t *testing.T) {
	data := []byte("x")
	f := newFixture(t, release("2.0.0", data), data)
	f.u.inst = plainFolder()
	if o, err := f.u.Check(context.Background()); o == nil || err != nil {
		t.Fatal(o, err)
	}
	if err := f.u.Apply(context.Background()); !errors.Is(err, ErrManagedElsewhere) {
		t.Fatal(err)
	}
	u, err := New(WithAppID("a"), WithVersion("1"), WithURL("https://example.org/u.json"), WithPublicKey(""))
	if err != nil || u.Status().HasPublicKey {
		t.Fatal(err)
	}
	if _, err := u.Check(context.Background()); !errors.Is(err, ErrNoPublicKey) {
		t.Fatal(err)
	}
}
