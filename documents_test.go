package oneapp

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDocumentArguments(t *testing.T) {
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	os.WriteFile("a b.note", []byte("x"), 0o644)
	p, _ := filepath.Abs("a b.note")
	u := (&url.URL{Scheme: "file", Path: filepath.ToSlash(p)}).String()
	var got []Document
	a := &App{cfg: config{OnDocument: func(_ *App, d Document) { got = append(got, d) }}}
	a.openDocuments([]string{"--flag", "missing", ".", "a b.note", u, "file://elsewhere/x"})
	if want := (Document{Path: p, Name: "a b.note"}); !slices.Equal(got, []Document{want, want}) && filepath.Separator == '/' {
		t.Fatalf("%+v", got)
	}
	if h := handoverArgs([]string{"--x", "a b.note", "other"}); !slices.Equal(h, []string{"--x", p, "other"}) {
		t.Fatal(h)
	}
}
