package settings_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"recursiveai.org/go/oneapp/settings"
)

type memPrefs struct{ Theme string }

func ExampleMemory() {
	var m settings.Memory
	s, _ := settings.OpenStorage(&m, memPrefs{Theme: "system"})
	s.Set(memPrefs{Theme: "dark"})
	again, _ := settings.OpenStorage(&m, memPrefs{})
	fmt.Println(again.Value().Theme)
	// Output: dark
}

func TestReloadTellsOfAChange(t *testing.T) {
	var m settings.Memory
	s, _ := settings.OpenStorage(&m, memPrefs{Theme: "system"})
	var got []string
	s.OnChange(func(p memPrefs) { got = append(got, p.Theme) })
	m.Write("settings.json", []byte(`{"Theme":"light"}`))
	s.Reload()
	s.Reload()
	if len(got) != 1 || got[0] != "light" {
		t.Fatalf("changes %q", got)
	}
}

func TestDataDirIsNamedForTheApp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("LocalAppData", t.TempDir())
	d, err := settings.DataDir("org.example.app")
	if err != nil || filepath.Base(d) != "org.example.app" {
		t.Fatalf("%q %v", d, err)
	}
}
