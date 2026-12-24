package pack

import (
	"bytes"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// unsquashfs, the reference reader, extracts what WriteSquashFS wrote.
func TestSquashFSReadByReference(t *testing.T) {
	tool, err := exec.LookPath("unsquashfs")
	if err != nil {
		t.Skip("unsquashfs is not installed")
	}
	rnd := rand.New(rand.NewSource(1))
	big := make([]byte, 300_000) // three blocks, one compressible, one not
	for i := range big {
		if i > 130_000 && i < 260_000 {
			big[i] = byte(rnd.Intn(256))
		}
	}
	root := SquashDir("", 0o755)
	root.Add("AppRun", &SquashNode{Data: []byte("#!/bin/sh\nexec true\n"), Mode: 0o755})
	root.Add("usr/bin/prog", &SquashNode{Data: big, Mode: 0o755})
	root.Add("usr/bin/link", &SquashNode{Link: "prog"})
	root.Add("empty", &SquashNode{})
	for i := 0; i < 700; i++ { // enough inodes to cross metadata blocks
		root.Add("many/f"+string(rune('a'+i%26))+itoa(i), &SquashNode{Data: []byte{byte(i)}})
	}
	var img bytes.Buffer
	if err := WriteSquashFS(&img, root, time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "x.sqfs")
	os.WriteFile(file, img.Bytes(), 0o644)
	out, err := exec.Command(tool, "-d", filepath.Join(dir, "r"), file).CombinedOutput()
	if err != nil {
		t.Fatalf("unsquashfs: %v\n%s", err, out)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "r/usr/bin/prog"))
	if !bytes.Equal(got, big) {
		t.Fatal("prog differs")
	}
	if l, _ := os.Readlink(filepath.Join(dir, "r/usr/bin/link")); l != "prog" {
		t.Fatalf("link %q", l)
	}
	if st, _ := os.Stat(filepath.Join(dir, "r/AppRun")); st == nil || st.Mode().Perm() != 0o755 {
		t.Fatal("AppRun mode")
	}
	for i := 0; i < 700; i += 97 {
		b, _ := os.ReadFile(filepath.Join(dir, "r/many/f"+string(rune('a'+i%26))+itoa(i)))
		if len(b) != 1 || b[0] != byte(i) {
			t.Fatalf("many %d: %v", i, b)
		}
	}
}
