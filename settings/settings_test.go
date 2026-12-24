package settings_test

import (
	"fmt"
	"os"
	"testing"

	"recursiveai.org/go/oneapp/settings"
)

type prefs struct {
	Accent string
	Zoom   int
}

func Example() {
	dir, _ := os.MkdirTemp("", "prefs")
	defer os.RemoveAll(dir)
	s, _ := settings.Open(dir, prefs{Accent: "blue"})
	s.Update(func(p *prefs) { p.Accent = "violet" })
	again, _ := settings.Open(dir, prefs{})
	fmt.Println(again.Value().Accent)
	// Output: violet
}

func TestDefaultsAndBadFile(t *testing.T) {
	dir := t.TempDir()
	s, _ := settings.Open(dir, prefs{Accent: "blue", Zoom: 2})
	os.WriteFile(s.Path(), []byte(`{"Accent":"red"}`), 0o600)
	if s.Reload() != nil || s.Value() != (prefs{"red", 2}) {
		t.Fatalf("value %+v", s.Value())
	}
	os.WriteFile(s.Path(), []byte(`{torn`), 0o600)
	if s.Reload() == nil || s.Value() != (prefs{"blue", 2}) {
		t.Fatalf("value %+v", s.Value())
	}
	if b, err := os.ReadFile(s.Path() + ".bad"); err != nil || string(b) != "{torn" {
		t.Fatalf("bad copy %q, %v", b, err)
	}
	n := 0
	s.OnChange(func(prefs) { n++ })
	s.Set(s.Value())
	s.Set(prefs{"green", 1})
	if n != 1 {
		t.Fatalf("OnChange ran %d times", n)
	}
}

func BenchmarkSet(b *testing.B) {
	s, _ := settings.Open(b.TempDir(), prefs{})
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		n++
		if err := s.Set(prefs{Zoom: n}); err != nil {
			b.Fatal(err)
		}
	}
}
