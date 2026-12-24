package pack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	_ "embed" // the runtime's source travels inside the tool
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed apprt/main.go
var runtimeSource []byte

// RuntimeBinary returns the AppImage runtime for the architecture ("amd64" or
// "arm64"), compiling the embedded source on first use and keeping the result
// in the user's cache. The runtime is written for this tool, so nothing is
// downloaded and nothing binary is kept in the repository.
func RuntimeBinary(ctx context.Context, goarch string) ([]byte, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, _ := os.UserHomeDir()
		cache = filepath.Join(home, ".cache")
	}
	sum := sha256.Sum256(runtimeSource)
	dir := filepath.Join(cache, "oneapp", "appimage-runtime")
	file := filepath.Join(dir, hex.EncodeToString(sum[:6])+"-"+goarch)
	if b, err := os.ReadFile(file); err == nil {
		return b, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	src, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(src)
	if err := os.WriteFile(filepath.Join(src, "main.go"), runtimeSource, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module appimageruntime\n\ngo 1.24\n"), 0o644); err != nil {
		return nil, err
	}
	out := filepath.Join(src, "runtime")
	if err := Build(ctx, BuildOptions{Dir: src, Output: out, GOOS: "linux", GOARCH: goarch, Release: true, Env: []string{"GOWORK=off", "GOFLAGS=-mod=mod"}}); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	off, err := ELFEnd(b)
	if err != nil {
		return nil, err
	}
	if off != int64(len(b)) {
		// Go's linker writes the section name table after the section header
		// table, but an AppImage's image starts where that table ends, so
		// the table moves to the end of the file.
		if b, err = moveSectionHeaders(b); err != nil {
			return nil, err
		}
	}
	b[8], b[9], b[10] = 'A', 'I', 2 // AppImage type 2 marker in the ELF identification padding
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o755); err == nil {
		os.Rename(tmp, file)
	}
	return b, nil
}

// ELFEnd returns the offset just past a 64-bit little-endian ELF file's
// section header table, where an AppImage's SquashFS image starts.
func ELFEnd(b []byte) (int64, error) {
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil {
		return 0, &Error{Code: "runtime_invalid", Message: "the runtime is not an ELF file: " + err.Error()}
	}
	defer f.Close()
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return 0, &Error{Code: "runtime_invalid", Message: "the runtime must be a little-endian 64-bit ELF file"}
	}
	shoff := int64(le64(b[0x28:]))
	shentsize := int64(le16(b[0x3A:]))
	shnum := int64(le16(b[0x3C:]))
	return shoff + shentsize*shnum, nil
}

// moveSectionHeaders appends a copy of the section header table and points
// the ELF header at it, so the table is the last thing in the file.
func moveSectionHeaders(b []byte) ([]byte, error) {
	shoff := int64(le64(b[0x28:]))
	size := int64(le16(b[0x3A:])) * int64(le16(b[0x3C:]))
	if shoff <= 0 || size <= 0 || shoff+size > int64(len(b)) {
		return nil, &Error{Code: "runtime_invalid", Message: "the runtime's section header table lies outside the file"}
	}
	table := slices.Clone(b[shoff : shoff+size])
	for len(b)%8 != 0 {
		b = append(b, 0)
	}
	binary.LittleEndian.PutUint64(b[0x28:], uint64(len(b)))
	return append(b, table...), nil
}

func le64(b []byte) uint64 {
	var v uint64
	for i := 7; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}
func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

// AppImageSpec describes an AppImage to write.
type AppImageSpec struct {
	Project *Project
	Icon    *IconInfo
	// Exe is the program; Arch is "amd64" or "arm64".
	Exe  string
	Arch string
	Time time.Time
}

// AppImageFileName is the file name: <Name>-<version>-<arch>.AppImage, with
// the name's spaces turned into underscores.
func AppImageFileName(p *Project, arch string) string {
	return fileSafeName(p.Name) + "-" + p.Version + "-" + archName(arch) + ".AppImage"
}

// fileSafeName keeps letters, digits, - _ and . of a name and turns the rest
// into underscores, so it is one path element on every system.
func fileSafeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		}
		return '_'
	}, name)
}

func archName(goarch string) string {
	if goarch == "arm64" {
		return "aarch64"
	}
	return "x86_64"
}

// BuildAppImage returns the AppImage's bytes: the runtime, then a SquashFS
// image of the AppDir (AppRun, the desktop entry, the icon, usr/bin/<program>).
func BuildAppImage(ctx context.Context, s AppImageSpec) ([]byte, error) {
	if s.Icon == nil {
		return nil, projectErr("icon_required", "an AppImage needs an icon; set \"icon\" in %s to a PNG or SVG file", File)
	}
	rt, err := RuntimeBinary(ctx, s.Arch)
	if err != nil {
		return nil, err
	}
	exe, err := os.ReadFile(s.Exe)
	if err != nil {
		return nil, err
	}
	icon, err := os.ReadFile(s.Icon.Path)
	if err != nil {
		return nil, err
	}
	prog := s.Project.PackageName
	entry := Entry{Name: s.Project.Name, Comment: s.Project.Comment, Categories: s.Project.Categories, Exec: prog, Icon: s.Project.ID,
		WMClass: s.Project.ID, Extra: [][2]string{{"X-AppImage-Version", s.Project.Version}}}
	mimes, defined := s.Project.mimeTypes()
	entry.MimeTypes = mimes
	if len(defined) > 0 {
		entry.Extra = append(entry.Extra, [2]string{"X-OneApp-Defines", strings.Join(defined, ";") + ";"})
	}
	ext := iconExt(s.Icon)
	root := SquashDir("", 0o755)
	root.Add("AppRun", &SquashNode{Mode: 0o755, Data: []byte("#!/bin/sh\nHERE=\"$(dirname \"$(readlink -f \"$0\")\")\"\nexec \"$HERE/usr/bin/" + prog + "\" \"$@\"\n")})
	if x := s.Project.mimePackage(); x != nil {
		root.Add("usr/share/mime/packages/"+s.Project.ID+".xml", &SquashNode{Mode: 0o644, Data: x})
	}
	root.Add(s.Project.ID+".desktop", &SquashNode{Mode: 0o644, Data: []byte(entry.Text())})
	root.Add(s.Project.ID+ext, &SquashNode{Mode: 0o644, Data: icon})
	root.Add(".DirIcon", &SquashNode{Mode: 0o644, Data: icon})
	root.Add("usr/bin/"+prog, &SquashNode{Mode: 0o755, Data: exe})
	// Bundled files sit beside the program, where oneapp.ResourceDir finds them.
	bundled, err := s.Project.BundledFiles(prog)
	if err != nil {
		return nil, err
	}
	for _, f := range bundled {
		root.Add("usr/bin/"+f.Path, &SquashNode{Mode: uint16(f.Mode), Data: f.Data})
	}
	if s.Time.IsZero() {
		s.Time = Epoch()
	}
	var img bytes.Buffer
	img.Write(rt)
	if err := WriteSquashFS(&img, root, s.Time); err != nil {
		return nil, err
	}
	return img.Bytes(), nil
}
