//go:build linux

// Command apprt is the AppImage runtime oneapp puts in front of the SquashFS
// image. It uses only the standard library and is compiled by `oneapp package`
// for the target architecture (this file is embedded in the oneapp tool).
//
// The image follows the AppImage type 2 layout: an ELF program whose section
// header table ends where a SquashFS 4 image starts, with "AI" and 2 in bytes
// 8 to 10 of the ELF identification. The runtime does not mount the image (a
// mount needs FUSE); it unpacks it to the user's cache folder once and runs
// AppRun from there. It answers the AppImage options that need no mount:
// --appimage-offset, --appimage-extract [PATTERN], --appimage-extract-and-run,
// --appimage-version and --appimage-help.
package main

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

const version = "oneapp-appimage-runtime 1"

func main() {
	self, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	if v := os.Getenv("APPIMAGE"); v != "" && len(os.Args) > 0 {
		// A runtime started by another AppImage keeps its own identity.
		_ = v
	}
	f, err := os.Open(self)
	if err != nil {
		fatal(err)
	}
	defer f.Close()
	off, err := imageOffset(f)
	if err != nil {
		fatal(err)
	}
	args := os.Args[1:]
	if len(args) > 0 && strings.HasPrefix(args[0], "--appimage-") {
		switch args[0] {
		case "--appimage-offset":
			fmt.Println(off)
		case "--appimage-version":
			fmt.Println(version)
		case "--appimage-help":
			fmt.Println("Usage: " + os.Args[0] + " [--appimage-offset | --appimage-extract [PATTERN] | --appimage-extract-and-run | --appimage-version] [args]")
		case "--appimage-extract":
			img, err := openImage(f, off)
			if err != nil {
				fatal(err)
			}
			pattern := ""
			if len(args) > 1 {
				pattern = args[1]
			}
			if err := img.extract("squashfs-root", pattern); err != nil {
				fatal(err)
			}
		case "--appimage-extract-and-run":
			run(f, off, self, args[1:])
		default:
			fatal(errors.New("unsupported option " + args[0] + " (this runtime does not mount the image; use --appimage-extract-and-run)"))
		}
		return
	}
	run(f, off, self, args)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "appimage runtime:", err)
	os.Exit(1)
}

// imageOffset returns where the SquashFS image starts: the end of the ELF
// file, which is the end of the section header table (the program header
// table when there are no sections).
func imageOffset(f *os.File) (int64, error) {
	var h [64]byte
	if _, err := f.ReadAt(h[:], 0); err != nil {
		return 0, err
	}
	if string(h[:4]) != "\x7fELF" || h[4] != 2 || h[5] != 1 {
		return 0, errors.New("the runtime is not a little-endian 64-bit ELF file")
	}
	shoff := int64(binary.LittleEndian.Uint64(h[0x28:]))
	shentsize := int64(binary.LittleEndian.Uint16(h[0x3A:]))
	shnum := int64(binary.LittleEndian.Uint16(h[0x3C:]))
	return shoff + shentsize*shnum, nil
}

// run unpacks the image once per image and runs AppRun from the copy.
func run(f *os.File, off int64, self string, args []string) {
	img, err := openImage(f, off)
	if err != nil {
		fatal(err)
	}
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		cache = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	// The superblock alone can be the same for two builds of a program (equal
	// sizes, a fixed build time), so the file's size and time are part of the
	// name: a replaced image is unpacked again.
	st, err := f.Stat()
	if err != nil {
		fatal(err)
	}
	sum := sha256.Sum256(fmt.Appendf(img.sb[:len(img.sb):len(img.sb)], "%d %d", st.Size(), st.ModTime().UnixNano()))
	dir := filepath.Join(cache, "oneapp-appimage", hex.EncodeToString(sum[:8]))
	if _, err := os.Stat(filepath.Join(dir, ".complete")); err != nil {
		if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
			fatal(err)
		}
		tmp, err := os.MkdirTemp(filepath.Dir(dir), "extract-")
		if err != nil {
			fatal(err)
		}
		if err := img.extract(tmp, ""); err != nil {
			os.RemoveAll(tmp)
			fatal(err)
		}
		os.WriteFile(filepath.Join(tmp, ".complete"), nil, 0o600)
		if err := os.Rename(tmp, dir); err != nil {
			os.RemoveAll(tmp) // another start unpacked the same image first
		}
	}
	set := []string{"APPIMAGE=" + self, "APPDIR=" + dir, "ARGV0=" + os.Args[0]}
	if wd, err := os.Getwd(); err == nil {
		set = append(set, "OWD="+wd)
	}
	env := withEnv(os.Environ(), set)
	argv := append([]string{filepath.Join(dir, "AppRun")}, args...)
	err = syscall.Exec(argv[0], argv, env)
	fatal(fmt.Errorf("starting AppRun: %w", err))
}

// withEnv returns env with the variables of set in place of any it had: a
// process reads the first of two settings, so appending is not enough when the
// image is started by another image.
func withEnv(env, set []string) []string {
	var out []string
next:
	for _, kv := range env {
		for _, s := range set {
			if strings.HasPrefix(kv, s[:strings.IndexByte(s, '=')+1]) {
				continue next
			}
		}
		out = append(out, kv)
	}
	return append(out, set...)
}

// image is a SquashFS 4 image: the subset oneapp writes (directories, files,
// symbolic links, zlib or stored blocks, no fragments).
type image struct {
	r                 io.ReaderAt
	sb                [96]byte
	inodes, dirs      int64
	blockSize         uint32
	root              uint64
	compressed, flags uint16
	// entries and written count what an extraction has done, against the
	// limits below: an image is untrusted input.
	entries int
	written int64
}

const (
	maxEntries = 1 << 20  // directory entries one extraction visits
	maxWritten = 16 << 30 // bytes one extraction writes
)

const maxMeta = 1 << 28 // bounds a metadata stream

func openImage(r io.ReaderAt, off int64) (*image, error) {
	img := &image{r: io.NewSectionReader(r, off, 1<<62)}
	if _, err := img.r.ReadAt(img.sb[:], 0); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if le.Uint32(img.sb[0:]) != 0x73717368 || le.Uint16(img.sb[28:]) != 4 {
		return nil, errors.New("the image is not SquashFS 4")
	}
	img.blockSize = le.Uint32(img.sb[12:])
	img.compressed = le.Uint16(img.sb[20:])
	img.flags = le.Uint16(img.sb[24:])
	if img.compressed != 1 {
		return nil, errors.New("the image uses a compressor this runtime lacks (only zlib)")
	}
	if img.blockSize < 4096 || img.blockSize > 1<<20 {
		return nil, errors.New("bad block size")
	}
	img.root = le.Uint64(img.sb[32:])
	img.inodes = int64(le.Uint64(img.sb[64:]))
	img.dirs = int64(le.Uint64(img.sb[72:]))
	return img, nil
}

// meta reads length bytes of a metadata stream starting at table+block, offset.
func (m *image) meta(table int64, block int64, offset int, length int) ([]byte, error) {
	var out []byte
	pos := table + block
	skip := offset
	for len(out) < length {
		var h [2]byte
		if _, err := m.r.ReadAt(h[:], pos); err != nil {
			return nil, err
		}
		v := binary.LittleEndian.Uint16(h[:])
		n := int(v & 0x7FFF)
		if n == 0 || n > 8192 {
			return nil, errors.New("bad metadata block")
		}
		raw := make([]byte, n)
		if _, err := m.r.ReadAt(raw, pos+2); err != nil {
			return nil, err
		}
		if v&0x8000 == 0 {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return nil, err
			}
			raw, err = io.ReadAll(io.LimitReader(zr, 8192))
			if err != nil {
				return nil, err
			}
		}
		if skip >= len(raw) {
			return nil, errors.New("metadata offset past its block")
		}
		out = append(out, raw[skip:]...)
		skip = 0
		pos += int64(2 + n)
		if len(out) > maxMeta {
			return nil, errors.New("metadata too large")
		}
	}
	return out[:length], nil
}

type inode struct {
	typ         uint16
	mode        uint16
	size        uint32
	blocks      []uint32
	link        string
	dirBlock    uint32
	dirSize     uint32
	dirOffset   uint16
	fileStart   uint32
	hasFragment bool
}

func (m *image) readInode(ref uint64) (*inode, error) {
	block, off := int64(ref>>16), int(ref&0xFFFF)
	head, err := m.meta(m.inodes, block, off, 16)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	in := &inode{typ: le.Uint16(head[0:]), mode: le.Uint16(head[2:])}
	switch in.typ {
	case 1:
		b, err := m.meta(m.inodes, block, off, 16+16)
		if err != nil {
			return nil, err
		}
		in.dirBlock = le.Uint32(b[16:])
		in.dirSize = uint32(le.Uint16(b[24:]))
		in.dirOffset = le.Uint16(b[26:])
	case 2:
		b, err := m.meta(m.inodes, block, off, 16+16)
		if err != nil {
			return nil, err
		}
		in.fileStart = le.Uint32(b[16:])
		in.hasFragment = le.Uint32(b[20:]) != 0xFFFFFFFF
		in.size = le.Uint32(b[28:])
		n := int((int64(in.size) + int64(m.blockSize) - 1) / int64(m.blockSize))
		if in.hasFragment {
			return nil, errors.New("fragments are not supported")
		}
		bl, err := m.meta(m.inodes, block, off, 16+16+4*n)
		if err != nil {
			return nil, err
		}
		for i := 0; i < n; i++ {
			in.blocks = append(in.blocks, le.Uint32(bl[32+4*i:]))
		}
	case 3:
		b, err := m.meta(m.inodes, block, off, 16+8)
		if err != nil {
			return nil, err
		}
		n := int(le.Uint32(b[20:]))
		if n > 4096 {
			return nil, errors.New("symbolic link target too long")
		}
		all, err := m.meta(m.inodes, block, off, 24+n)
		if err != nil {
			return nil, err
		}
		in.link = string(all[24:])
	default:
		return nil, fmt.Errorf("inode type %d is not supported", in.typ)
	}
	return in, nil
}

type dirent struct {
	name string
	ref  uint64
	typ  uint16
}

func (m *image) readDir(in *inode) ([]dirent, error) {
	if in.dirSize < 3 {
		return nil, nil
	}
	b, err := m.meta(m.dirs, int64(in.dirBlock), int(in.dirOffset), int(in.dirSize)-3)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	var out []dirent
	for len(b) > 0 {
		if len(b) < 12 {
			return nil, errors.New("bad directory listing")
		}
		count, start := int(le.Uint32(b[0:]))+1, le.Uint32(b[4:])
		b = b[12:]
		for i := 0; i < count; i++ {
			if len(b) < 8 {
				return nil, errors.New("bad directory listing")
			}
			off, typ, n := le.Uint16(b[0:]), le.Uint16(b[4:]), int(le.Uint16(b[6:]))+1
			if len(b) < 8+n {
				return nil, errors.New("bad directory listing")
			}
			out = append(out, dirent{name: string(b[8 : 8+n]), ref: uint64(start)<<16 | uint64(off), typ: typ})
			b = b[8+n:]
		}
	}
	return out, nil
}

func (m *image) readFile(in *inode, w io.Writer) error {
	pos := int64(in.fileStart)
	left := int64(in.size)
	for _, b := range in.blocks {
		n := int64(b & 0xFFFFFF)
		if n > int64(m.blockSize) {
			return errors.New("bad block size")
		}
		raw := make([]byte, n)
		if _, err := m.r.ReadAt(raw, pos); err != nil {
			return err
		}
		pos += n
		if b&(1<<24) == 0 {
			zr, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				return err
			}
			raw, err = io.ReadAll(io.LimitReader(zr, int64(m.blockSize)))
			if err != nil {
				return err
			}
		}
		if int64(len(raw)) > left {
			raw = raw[:left]
		}
		if m.written += int64(len(raw)); m.written > maxWritten {
			return errors.New("the image holds too much data")
		}
		if _, err := w.Write(raw); err != nil {
			return err
		}
		left -= int64(len(raw))
	}
	if left != 0 {
		return errors.New("file shorter than its size")
	}
	return nil
}

// extract unpacks the image into dest. A pattern selects entries by path
// (a shell pattern on the whole path or on any leading part of it).
func (m *image) extract(dest, pattern string) error {
	root, err := m.readInode(m.root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return m.walk(root, dest, "", pattern, 0, nil)
}

func match(pattern, p string) bool {
	if pattern == "" {
		return true
	}
	pattern = strings.TrimPrefix(pattern, "/")
	if ok, _ := path.Match(pattern, p); ok {
		return true
	}
	// A directory is wanted when the pattern names something below it.
	return strings.HasPrefix(pattern, p+"/") || strings.HasPrefix(p, strings.TrimSuffix(pattern, "*"))
}

func (m *image) walk(dir *inode, dest, rel, pattern string, depth int, open [][2]uint32) error {
	if depth > 64 {
		return errors.New("directories nested too deeply")
	}
	ents, err := m.readDir(dir)
	if err != nil {
		return err
	}
	// A directory that lists itself, directly or through its children, would
	// be walked forever.
	key := [2]uint32{dir.dirBlock, uint32(dir.dirOffset)}
	if slices.Contains(open, key) {
		return errors.New("a directory in the image contains itself")
	}
	open = append(open, key)
	for _, e := range ents {
		if m.entries++; m.entries > maxEntries {
			return errors.New("the image has too many entries")
		}
		if e.name == "" || e.name == "." || e.name == ".." || strings.ContainsRune(e.name, '/') {
			return errors.New("bad name in the image")
		}
		p := path.Join(rel, e.name)
		if !match(pattern, p) {
			continue
		}
		in, err := m.readInode(e.ref)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(p))
		if err := noLinkAbove(dest, target); err != nil {
			return err
		}
		switch in.typ {
		case 1:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			if err := m.walk(in, dest, p, pattern, depth+1, open); err != nil {
				return err
			}
		case 2:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(in.mode&0o777))
			if err != nil {
				return err
			}
			err = m.readFile(in, out)
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			os.Chmod(target, os.FileMode(in.mode&0o777))
		case 3:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			os.Remove(target)
			if err := os.Symlink(in.link, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// noLinkAbove refuses a target whose parent folders (below dest) include a
// symbolic link: an image that links "x" to "/etc" and then holds "x/passwd"
// must not write outside the folder it is unpacked into.
func noLinkAbove(dest, target string) error {
	rel, err := filepath.Rel(dest, filepath.Dir(target))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("a path in the image leaves the destination")
	}
	cur := dest
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		if st, err := os.Lstat(cur); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return errors.New("a path in the image goes through a symbolic link")
		}
	}
	return nil
}
