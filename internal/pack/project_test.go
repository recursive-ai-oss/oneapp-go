package pack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte(`{"id": "org.example.My-App"}`), 0o644)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "org.example.My-App" || p.Version != "1.0.0" || p.PackageName != "my-app" || p.Main != "." || p.DebSection != "utils" {
		t.Fatalf("defaults: %+v", p)
	}
	for _, bad := range []string{`{"id": "nodots"}`, `{"id": "a.b", "version": "v1"}`, `{"id": "a.b", "packageName": "A"}`, `{"id": "a.b", "unknown": 1}`, `[]`, ``} {
		os.WriteFile(filepath.Join(dir, File), []byte(bad), 0o644)
		if _, err := Load(dir); err == nil {
			t.Errorf("%q loads", bad)
		}
	}
}

// oneapp.json is read from the project folder, which may be someone else's.
func FuzzLoad(f *testing.F) {
	f.Add([]byte(`{"id": "org.example.app", "version": "1.2.3", "debDepends": ["a", "b"]}`))
	f.Add([]byte(`{"id": "a.b", "main": "./cmd/x", "web": "site"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, File), b, 0o644)
		p, err := Load(dir)
		if err == nil && (p.ID == "" || p.PackageName == "" || p.Version == "") {
			t.Fatalf("loaded with empty fields: %+v", p)
		}
	})
}

// readAr returns the members of an ar archive, deb(5) style.
func readAr(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	if !bytes.HasPrefix(b, []byte("!<arch>\n")) {
		t.Fatal("not an ar archive")
	}
	b = b[8:]
	out := map[string][]byte{}
	for len(b) > 0 {
		if len(b) < 60 || string(b[58:60]) != "`\n" {
			t.Fatal("bad ar header")
		}
		name := strings.TrimRight(strings.TrimSpace(string(b[:16])), "/")
		var n int
		for _, c := range strings.TrimSpace(string(b[48:58])) {
			n = n*10 + int(c-'0')
		}
		out[name] = b[60 : 60+n]
		b = b[60+n:]
		if n%2 == 1 {
			b = b[1:]
		}
	}
	return out
}

func untar(t *testing.T, gz []byte) map[string][]byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	out := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out[strings.TrimPrefix(h.Name, "./")] = b
	}
}

func TestDebLayout(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "prog")
	os.WriteFile(exe, []byte("\x7fELF not really"), 0o755)
	p := &Project{ID: "org.example.app", Name: "Example App", Comment: "An app", Categories: "Utility;", Version: "1.2.3", Maintainer: "A <a@example.org>", PackageName: "exampleapp", DebSection: "utils", License: "MIT"}
	var buf bytes.Buffer
	if err := writeDeb(&buf, p, nil, exe, "amd64", []string{"libc6 (>= 2.17)"}); err != nil {
		t.Fatal(err)
	}
	ar := readAr(t, buf.Bytes())
	if string(ar["debian-binary"]) != "2.0\n" {
		t.Fatalf("debian-binary %q", ar["debian-binary"])
	}
	control := untar(t, ar["control.tar.gz"])
	for _, want := range []string{"Package: exampleapp", "Version: 1.2.3", "Architecture: amd64", "Maintainer: A <a@example.org>", "Depends: libc6 (>= 2.17)"} {
		if !strings.Contains(string(control["control"]), want) {
			t.Errorf("control lacks %q:\n%s", want, control["control"])
		}
	}
	data := untar(t, ar["data.tar.gz"])
	// md5sums lists every file of the data archive, with the sum of its bytes.
	sums := string(control["md5sums"])
	for name, b := range data {
		if len(b) == 0 {
			continue
		}
		h := md5.Sum(b)
		if !strings.Contains(sums, hex.EncodeToString(h[:])+"  "+name+"\n") {
			t.Errorf("md5sums lacks %s", name)
		}
	}
	if !strings.Contains(string(data["usr/share/applications/org.example.app.desktop"]), "Name=Example App") {
		t.Errorf("desktop entry missing or wrong; files: %v", keys(data))
	}
}

func keys(m map[string][]byte) []string {
	var k []string
	for n := range m {
		k = append(k, n)
	}
	return k
}
