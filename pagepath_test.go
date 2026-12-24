package oneapp

import (
	"net/url"
	"path/filepath"
	"testing"
)

// The page asks with the reference resolved against its base address, which
// is not the reference as written.
func TestPagePathOfResolvedDrive(t *testing.T) {
	base, err := url.Parse("file:///C:/Users/a/site/")
	if err != nil {
		t.Fatal(err)
	}
	for written, want := range map[string]string{
		`C:\Users\My Docs/note.app`: `c:\Users\My Docs/note.app`,
		"C:/Users/My Docs/note.app": "c:/Users/My Docs/note.app",
	} {
		ref, err := url.Parse(written)
		if err != nil {
			t.Fatal(err)
		}
		resolved := base.ResolveReference(ref).String()
		if got, ok := pagePath("windows", resolved); !ok || got != filepath.FromSlash(want) {
			t.Errorf("%s resolved to %s: %q %v, want %q", written, resolved, got, ok, want)
		}
	}
}

func TestPagePathWindowsDrive(t *testing.T) {
	for ref, want := range map[string]string{
		`c:\Users\a\site/note.app`: filepath.FromSlash(`c:\Users\a\site/note.app`),
		"C:/site/page.html#top":    filepath.FromSlash("C:/site/page.html"),
	} {
		if got, ok := pagePath("windows", ref); !ok || got != want {
			t.Errorf("%s: %q %v, want %q", ref, got, ok, want)
		}
		if got, ok := pagePath("linux", ref); ok {
			t.Errorf("%s on Linux names %q", ref, got)
		}
	}
	for _, ref := range []string{"c:relative", "https://example.com/a", "1:/a", "data:text/html,x"} {
		if got, ok := pagePath("windows", ref); ok {
			t.Errorf("%s names %q", ref, got)
		}
	}
}
