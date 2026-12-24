package oneapp

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHeadlessPlacement(t *testing.T) {
	t.Setenv("ONEAPP_DISPLAYS", "0,0,1000,800;1000,0,1600,900")
	dir := t.TempDir()
	open := func() (*App, *Window) {
		a, err := New(WithHeadless(true), WithHTML("<p>x</p>"), WithSize(400, 300), WithStateDir(dir), WithRememberPlacement("main"))
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		return a, a.Main()
	}
	a, w := open()
	if err := w.MoveToDisplay(1); err != nil {
		t.Fatal(err)
	}
	if got := w.Bounds(); got != (Rect{1600, 300, 400, 300}) {
		t.Fatalf("on the second display: %v", got)
	}
	w.Maximize()
	if w.State() != StateMaximized || w.Bounds() != (Rect{1000, 0, 1600, 900}) || w.NormalBounds() != (Rect{1600, 300, 400, 300}) {
		t.Fatalf("maximized: %v %v %v", w.State(), w.Bounds(), w.NormalBounds())
	}
	a.observeWindows()
	a.Close()
	_, w = open()
	if w.State() != StateMaximized || w.NormalBounds() != (Rect{1600, 300, 400, 300}) {
		t.Fatalf("reopened: %v %v", w.State(), w.NormalBounds())
	}
}

func TestParseDisplays(t *testing.T) {
	ds := parseDisplays("0,0,100,100,2;bad;1,2,3;0,0,-1,5;5,5,10,10")
	if len(ds) != 2 || ds[0].Scale != 2 || !ds[0].Primary || ds[1].Primary {
		t.Fatalf("%+v", ds)
	}
}

func FuzzParseDisplays(f *testing.F) {
	f.Add("0,0,1000,800;1000,0,1600,900,2")
	f.Fuzz(func(t *testing.T, s string) {
		for _, d := range parseDisplays(s) {
			if !(d.Bounds.Width > 0 && d.Bounds.Height > 0 && d.Scale > 0) {
				t.Fatalf("%+v", d)
			}
		}
	})
}

func TestSetDefaultsKeepsOtherLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "mimeapps.list")
	if err := os.WriteFile(p, []byte("[Default Applications]\nx-scheme-handler/other=other.desktop\n\n[Added Associations]\ntext/plain=ed.desktop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	types := []string{"x-scheme-handler/a"}
	for _, on := range []bool{true, true} {
		if err := setDefaults(p, "me.desktop", types, on); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(p)
	if strings.Count(string(b), "x-scheme-handler/a=me.desktop") != 1 || !strings.Contains(string(b), "other=other.desktop") || !strings.Contains(string(b), "text/plain=ed.desktop") {
		t.Fatalf("registered:\n%s", b)
	}
	if err := setDefaults(p, "me.desktop", types, false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if strings.Contains(string(b), "me.desktop") || !strings.Contains(string(b), "other=other.desktop") {
		t.Fatalf("unregistered:\n%s", b)
	}
}

func TestRecentDocumentsClearOnlyOwn(t *testing.T) {
	switch runtime.GOOS {
	case "windows":
		t.Skip("the list read here is the freedesktop one")
	case "darwin":
		// AppKit keeps it, on a main thread that turns its run loop, which a
		// test here does not have. The platform library's tests cover it.
		t.Skip("macOS keeps the list in AppKit, which needs the main run loop")
	}
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	list := filepath.Join(data, "recently-used.xbel")
	other := `<bookmark href="file:///kept.txt"><info><metadata><bookmark:applications><bookmark:application name="other"/></bookmark:applications></metadata></info></bookmark>`
	os.WriteFile(list, []byte(strings.Replace(xbelHead, "</xbel>", other+"\n</xbel>", 1)), 0o600)
	doc := filepath.Join(data, "a b.txt")
	os.WriteFile(doc, []byte("x"), 0o600)
	a := &App{cfg: config{ID: "me", desktopSpec: desktopConfig{services: DesktopServicesReal}}}
	if err := a.AddRecentDocument(doc, ""); err != nil {
		if err != nil && strings.Contains(err.Error(), "Linux") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(list); !strings.Contains(string(b), "a%20b.txt") {
		t.Fatalf("added:\n%s", b)
	}
	if err := a.ClearRecentDocuments(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(list); strings.Contains(string(b), "a%20b.txt") || !strings.Contains(string(b), "kept.txt") {
		t.Fatalf("cleared:\n%s", b)
	}
}
