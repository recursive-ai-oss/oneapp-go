package sysfont

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// testFont is a font file with only a name table and an OS/2 table.
func testFont(family string, weight uint16) []byte {
	u := utf16.Encode([]rune(family))
	name := binary.BigEndian.AppendUint16(nil, 0)
	name = binary.BigEndian.AppendUint16(name, 1)
	name = binary.BigEndian.AppendUint16(name, 18)
	for _, v := range []uint16{3, 1, 0x409, 1, uint16(2 * len(u)), 0} {
		name = binary.BigEndian.AppendUint16(name, v)
	}
	for _, v := range u {
		name = binary.BigEndian.AppendUint16(name, v)
	}
	os2 := make([]byte, 96)
	binary.BigEndian.PutUint16(os2[4:], weight)
	out := []byte{0, 1, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0}
	at := 12 + 32
	for _, t := range []struct {
		tag  string
		data []byte
	}{{"OS/2", os2}, {"name", name}} {
		out = append(out, t.tag...)
		out = binary.BigEndian.AppendUint32(out, 0)
		out = binary.BigEndian.AppendUint32(out, uint32(at))
		out = binary.BigEndian.AppendUint32(out, uint32(len(t.data)))
		at += len(t.data)
	}
	return append(append(out, os2...), name...)
}

func TestFamilyFilesFindsInstalledFaces(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{"r.ttf": testFont("Kit Sans", 400), "b.ttf": testFont("Kit Sans", 700), "x.ttf": []byte("not a font")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := New(dir)
	if got := p.Families(); !slices.Equal(got, []string{"Kit Sans"}) {
		t.Fatalf("families %q", got)
	}
	if got := len(p.FamilyFiles("kit sans")); got != 2 {
		t.Fatalf("files %d, want the regular and the bold", got)
	}
	if !p.Installed("Kit Sans") || p.Installed("Other") {
		t.Fatal("installed")
	}
}

func TestFontconfigDirs(t *testing.T) {
	conf := `<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "fonts.dtd"><fontconfig><dir>/usr/share/fonts</dir><dir prefix="xdg">fonts</dir><dir>~/.fonts</dir></fontconfig>`
	got := confDirs(strings.NewReader(conf), "/h", "/d")
	// The expanded ones are joined as the system writes paths.
	want := []string{"/usr/share/fonts", filepath.Join("/d", "fonts"), filepath.Join("/h", ".fonts")}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func FuzzReadFaces(f *testing.F) {
	f.Add(testFont("A", 400))
	f.Add([]byte("ttcf\x00\x01\x00\x00\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, fc := range readFaces(bytes.NewReader(data)) {
			if fc.family == "" {
				t.Fatal("face without a family")
			}
		}
	})
}
