package pack

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unstore reads a Brotli stream made only of uncompressed meta-blocks, the
// way RFC 7932 sections 9.1 and 9.2 lay them out.
func unstore(t *testing.T, b []byte) []byte {
	t.Helper()
	var out []byte
	if len(b) == 0 || b[0]&1 != 0 {
		t.Fatalf("stream header %x is not a 16-bit window", b[:1])
	}
	bit := 1
	read := func(n int) uint32 {
		var v uint32
		for i := 0; i < n; i++ {
			v |= uint32(b[bit/8]>>(bit%8)&1) << i
			bit++
		}
		return v
	}
	for {
		if read(1) == 1 { // ISLAST
			if read(1) != 1 {
				t.Fatal("last meta-block is not empty")
			}
			if len(b) != (bit+7)/8 {
				t.Fatalf("%d bytes after the last meta-block", len(b)-(bit+7)/8)
			}
			return out
		}
		if read(2) != 0 {
			t.Fatal("meta-block header is not 4 nibbles")
		}
		n := int(read(16)) + 1
		if read(1) != 1 {
			t.Fatal("meta-block is not uncompressed")
		}
		start := (bit + 7) / 8
		out = append(out, b[start:start+n]...)
		bit = (start + n) * 8
	}
}

func TestBrotliStoreRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 65535, 65536, 65537, 200000} {
		in := bytes.Repeat([]byte("abc\x00\xff"), n/5+1)[:n]
		if got := unstore(t, brotliStore(in)); !bytes.Equal(got, in) {
			t.Fatalf("%d bytes: round trip differs", n)
		}
	}
}

func TestPackageWeb(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a WebAssembly program")
	}
	t.Setenv("GOWORK", "off") // the project is a module of its own
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module webtest\n\ngo 1.24\n")
	write("main.go", "package main\n\nfunc main() {}\n")
	write("oneapp.json", `{"id": "org.example.web test", "name": "Web Test", "version": "2.1.0"}`)
	if _, err := Load(dir); err == nil {
		t.Fatal("an id with a space loads")
	}
	write("oneapp.json", `{"id": "org.example.webtest", "name": "Web Test", "version": "2.1.0"}`)

	out := filepath.Join(dir, "out")
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "web", Output: out})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(out, "Web_Test-2.1.0-web")
	if res.Folder != want || res.Entry != "index.html" || res.Format != "web" || res.Package != "Web Test" || res.Version != "2.1.0" {
		t.Fatalf("result %+v, want folder %s", res, want)
	}
	for _, f := range []string{"app.wasm", "wasm_exec.js", "oneapp-browser.js", "oneapp-glue.js", "oneui-browser.js", "index.html"} {
		b, err := os.ReadFile(filepath.Join(want, f))
		if err != nil || len(b) == 0 {
			t.Fatalf("%s missing from the site: %v", f, err)
		}
		gz, err := os.ReadFile(filepath.Join(want, f+".gz"))
		if err != nil {
			t.Fatalf("%s has no gzip copy", f)
		}
		zr, err := gzip.NewReader(bytes.NewReader(gz))
		if err != nil {
			t.Fatal(err)
		}
		if back, _ := io.ReadAll(zr); !bytes.Equal(back, b) {
			t.Fatalf("%s.gz does not hold %s", f, f)
		}
		br, err := os.ReadFile(filepath.Join(want, f+".br"))
		if err != nil || !bytes.Equal(unstore(t, br), b) {
			t.Fatalf("%s.br does not hold %s: %v", f, f, err)
		}
	}
	page, _ := os.ReadFile(filepath.Join(want, "index.html"))
	if !strings.Contains(string(page), "<title>Web Test</title>") || !strings.Contains(string(page), "oneapp-browser.js") {
		t.Fatalf("default page:\n%s", page)
	}
	// The WebAssembly header: magic and version 1.
	wasm, _ := os.ReadFile(filepath.Join(want, "app.wasm"))
	if len(wasm) < 8 || binary.LittleEndian.Uint32(wasm) != 0x6d736100 {
		t.Fatal("app.wasm is not WebAssembly")
	}

	// A project's own web folder replaces the default page.
	write("web/index.html", "<p>mine</p>")
	write("web/css/site.css", "p{}")
	res, err = Package(context.Background(), PackageOptions{Dir: dir, Format: "web", Output: out})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(res.Folder, "index.html")); string(b) != "<p>mine</p>" {
		t.Fatalf("index.html is %q", b)
	}
	if _, err := os.Stat(filepath.Join(res.Folder, "css", "site.css.gz")); err != nil {
		t.Fatal("a copied style sheet has no gzip copy")
	}
}
