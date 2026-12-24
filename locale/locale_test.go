package locale_test

import (
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	"recursiveai.org/go/oneapp/locale"
)

func files(kv ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = &fstest.MapFile{Data: []byte(kv[i+1])}
	}
	return m
}

func ExampleLoad() {
	c, err := locale.Load(files(
		"Strings.json", `{"hello": "Hello, {name}", "braces": "{{x}}"}`,
		"Strings.ar.json", `{"hello": "أهلا، {name}"}`,
	), "en")
	if err != nil {
		panic(err)
	}
	s := c.For("ar-EG")
	fmt.Println(s.Lang(), s.Dir(), s.Text("hello", "Sam"), s.Text("braces"), c.For("fr").Lang())
	// Output: ar rtl أهلا، Sam {x} en
}

func TestLoadRefuses(t *testing.T) {
	for name, fsys := range map[string]fstest.MapFS{
		"no neutral":   files("Strings.ar.json", `{}`),
		"extra key":    files("Strings.json", `{}`, "Strings.ar.json", `{"a": "b"}`),
		"placeholders": files("Strings.json", `{"a": "{id}"}`, "Strings.ar.json", `{"a": "{name}"}`),
		"braces":       files("Strings.json", `{"a": "{id"}`),
		"not strings":  files("Strings.json", `{"a": 1}`),
	} {
		if _, err := locale.Load(fsys, ""); !errors.Is(err, locale.ErrStrings) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzLoad(f *testing.F) {
	f.Add(`{"a": "{x} {{ }} {y}"}`, `{"a": "{y}{x}"}`)
	f.Fuzz(func(t *testing.T, neutral, ar string) {
		c, err := locale.Load(files("S.json", neutral, "S.ar.json", ar), "")
		if err != nil {
			return
		}
		c.For("ar").Text("a", "1")
	})
}

func TestBestTakesAnotherRegion(t *testing.T) {
	c, err := locale.Load(fstest.MapFS{
		"Strings.json":       {Data: []byte(`{}`)},
		"Strings.de-DE.json": {Data: []byte(`{}`)},
	}, "en")
	if err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]string{"de-AT": "de-DE", "de": "de-DE", "en-GB": "en", "zz": "en"} {
		if got := c.Best(tag); got != want {
			t.Errorf("Best(%q) = %q, want %q", tag, got, want)
		}
	}
}
