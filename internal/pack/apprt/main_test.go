//go:build linux

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"recursiveai.org/go/oneapp/internal/pack"
)

func sampleImage(t testing.TB) []byte {
	t.Helper()
	big := bytes.Repeat([]byte("0123456789"), 40_000) // several blocks
	root := pack.SquashDir("", 0o755)
	root.Add("AppRun", &pack.SquashNode{Data: []byte("#!/bin/sh\n"), Mode: 0o755})
	root.Add("usr/bin/prog", &pack.SquashNode{Data: big, Mode: 0o755})
	root.Add("usr/bin/link", &pack.SquashNode{Link: "prog"})
	var img bytes.Buffer
	if err := pack.WriteSquashFS(&img, root, time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
	return img.Bytes()
}

// The runtime reads what the writer made: same tree, same bytes.
func TestExtractRoundTrip(t *testing.T) {
	img, err := openImage(bytes.NewReader(sampleImage(t)), 0)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if err := img.extract(dest, ""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "usr/bin/prog"))
	if err != nil || len(got) != 400_000 || string(got[:10]) != "0123456789" {
		t.Fatalf("usr/bin/prog: %d bytes, %v", len(got), err)
	}
	if l, err := os.Readlink(filepath.Join(dest, "usr/bin/link")); err != nil || l != "prog" {
		t.Fatalf("link is %q, %v", l, err)
	}
	st, err := os.Stat(filepath.Join(dest, "AppRun"))
	if err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("AppRun: %v %v", st, err)
	}
}

// A damaged image is an error, never a panic or a runaway read.
func FuzzOpenImage(f *testing.F) {
	good := sampleImage(f)
	f.Add(good)
	f.Add(good[:96])
	f.Fuzz(func(t *testing.T, b []byte) {
		img, err := openImage(bytes.NewReader(b), 0)
		if err != nil {
			return
		}
		_ = img.extract(t.TempDir(), "")
	})
}

// An image that links a folder name to somewhere else, then holds a file
// under that name, must not write there.
func TestNoLinkAbove(t *testing.T) {
	dest, other := t.TempDir(), t.TempDir()
	if err := os.Symlink(other, filepath.Join(dest, "x")); err != nil {
		t.Fatal(err)
	}
	if err := noLinkAbove(dest, filepath.Join(dest, "x", "passwd")); err == nil {
		t.Fatal("a path through a symbolic link is accepted")
	}
	if err := noLinkAbove(dest, filepath.Join(dest, "y", "z", "f")); err != nil {
		t.Fatalf("a plain path is refused: %v", err)
	}
	if err := noLinkAbove(dest, filepath.Join(dest, "..", "f")); err == nil {
		t.Fatal("a path outside the destination is accepted")
	}
}
