package pack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5"
	"debug/elf"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DebFile is one regular file or link in a deb's data archive.
type DebFile struct {
	// Path is the install path without a leading slash, such as usr/bin/app.
	Path string
	// Data is the content; Link, when set, makes it a symbolic link instead.
	Data []byte
	Link string
	Mode int64
}

// DebSpec describes a deb to write.
type DebSpec struct {
	Package, Version, Arch, Maintainer string
	Section, Homepage, Description     string
	Depends, Recommends                []string
	Files                              []DebFile
	// Time stamps every entry; zero means now (SOURCE_DATE_EPOCH if set).
	Time time.Time
}

// Epoch returns the archive time: SOURCE_DATE_EPOCH when set.
func Epoch() time.Time {
	if v := os.Getenv("SOURCE_DATE_EPOCH"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return time.Unix(n, 0).UTC()
		}
	}
	return time.Now().UTC().Truncate(time.Second)
}

// BuildDeb writes the package as the ar archive deb(5) describes:
// debian-binary, control.tar.gz and data.tar.gz.
func BuildDeb(w io.Writer, s DebSpec) error {
	if s.Time.IsZero() {
		s.Time = Epoch()
	}
	files := append([]DebFile(nil), s.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	var data bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&data, gzip.BestCompression)
	tw := tar.NewWriter(gz)
	dirs := map[string]bool{}
	var md5s strings.Builder
	var size int64
	put := func(h *tar.Header, body []byte) error {
		h.Uid, h.Gid, h.Uname, h.Gname, h.ModTime, h.Format = 0, 0, "root", "root", s.Time, tar.FormatUSTAR
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		_, err := tw.Write(body)
		return err
	}
	var order []string
	for _, f := range files {
		for d := path.Dir(f.Path); d != "." && d != "/"; d = path.Dir(d) {
			if !dirs[d] {
				dirs[d] = true
				order = append(order, d)
			}
		}
	}
	sort.Strings(order)
	if err := put(&tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755}, nil); err != nil {
		return err
	}
	for _, d := range order {
		if err := put(&tar.Header{Name: "./" + d + "/", Typeflag: tar.TypeDir, Mode: 0o755}, nil); err != nil {
			return err
		}
	}
	for _, f := range files {
		if f.Link != "" {
			if err := put(&tar.Header{Name: "./" + f.Path, Typeflag: tar.TypeSymlink, Linkname: f.Link, Mode: 0o777}, nil); err != nil {
				return err
			}
			continue
		}
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		if err := put(&tar.Header{Name: "./" + f.Path, Typeflag: tar.TypeReg, Mode: mode, Size: int64(len(f.Data))}, f.Data); err != nil {
			return err
		}
		sum := md5.Sum(f.Data)
		fmt.Fprintf(&md5s, "%s  %s\n", hex.EncodeToString(sum[:]), f.Path)
		size += int64(len(f.Data))
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}

	var ctl strings.Builder
	fmt.Fprintf(&ctl, "Package: %s\nVersion: %s\nArchitecture: %s\nMaintainer: %s\nInstalled-Size: %d\n", s.Package, s.Version, s.Arch, s.Maintainer, (size+1023)/1024)
	if len(s.Depends) > 0 {
		fmt.Fprintf(&ctl, "Depends: %s\n", strings.Join(s.Depends, ", "))
	}
	if len(s.Recommends) > 0 {
		fmt.Fprintf(&ctl, "Recommends: %s\n", strings.Join(s.Recommends, ", "))
	}
	fmt.Fprintf(&ctl, "Section: %s\nPriority: optional\n", s.Section)
	if s.Homepage != "" {
		fmt.Fprintf(&ctl, "Homepage: %s\n", s.Homepage)
	}
	ctl.WriteString("Description: " + debDescription(s.Description) + "\n")
	var control bytes.Buffer
	cgz, _ := gzip.NewWriterLevel(&control, gzip.BestCompression)
	ctw := tar.NewWriter(cgz)
	for _, f := range []struct {
		name string
		body string
	}{{"control", ctl.String()}, {"md5sums", md5s.String()}} {
		h := &tar.Header{Name: "./" + f.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f.body)), Uname: "root", Gname: "root", ModTime: s.Time, Format: tar.FormatUSTAR}
		if err := ctw.WriteHeader(h); err != nil {
			return err
		}
		io.WriteString(ctw, f.body)
	}
	if err := ctw.Close(); err != nil {
		return err
	}
	if err := cgz.Close(); err != nil {
		return err
	}

	if _, err := io.WriteString(w, "!<arch>\n"); err != nil {
		return err
	}
	for _, m := range []struct {
		name string
		body []byte
	}{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", control.Bytes()}, {"data.tar.gz", data.Bytes()}} {
		if err := arMember(w, m.name, m.body, s.Time); err != nil {
			return err
		}
	}
	return nil
}

// debDescription formats a synopsis and long description (Debian Policy 5.6.13):
// continuation lines start with a space, blank lines are a single dot.
func debDescription(d string) string {
	lines := strings.Split(strings.TrimRight(d, "\n"), "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "" {
			lines[i] = " ."
		} else {
			lines[i] = " " + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

// arMember writes one member of an ar archive (the common format: a 60-byte
// header of fixed-width ASCII fields, data padded to an even length).
func arMember(w io.Writer, name string, body []byte, t time.Time) error {
	hdr := fmt.Sprintf("%-16s%-12d%-6d%-6d%-8o%-10d`\n", name+"/", t.Unix(), 0, 0, 0o100644, len(body))
	if len(hdr) != 60 {
		return fmt.Errorf("ar header is %d bytes", len(hdr))
	}
	if _, err := io.WriteString(w, hdr); err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if len(body)%2 == 1 {
		_, err := io.WriteString(w, "\n")
		return err
	}
	return nil
}

// libraryPackages maps a shared library a program needs to the Debian package
// that holds it.
var libraryPackages = map[string]string{
	"libc.so.6": "libc6", "libm.so.6": "libc6", "libdl.so.2": "libc6", "libpthread.so.0": "libc6",
	"librt.so.1": "libc6", "libresolv.so.2": "libc6", "libutil.so.1": "libc6",
	"ld-linux-x86-64.so.2": "libc6", "ld-linux-aarch64.so.1": "libc6",
	"libstdc++.so.6": "libstdc++6", "libgcc_s.so.1": "libgcc-s1", "libz.so.1": "zlib1g",
}

// loadedLibraries are the libraries the program opens at run time with the
// dynamic loader, which never show as needed libraries: the Vulkan loader,
// and the Wayland and X11 client libraries oneplatform picks between.
var loadedLibraries = []string{"libvulkan1", "libwayland-client0", "libx11-6", "libxkbcommon0"}

// DebDepends computes Depends from the program file: the packages of its
// needed libraries, libc6 at the newest GLIBC version it references (or a
// floor for a static program, which still opens libraries through the loader),
// and the libraries it loads at run time.
func DebDepends(exe string, extra []string) ([]string, error) {
	const floor = "2.17"
	need := map[string]bool{"libc6": true}
	glibc := floor
	f, err := elf.Open(exe)
	if err != nil {
		return nil, &Error{Code: "not_an_executable", Message: exe + " is not an ELF program: " + err.Error()}
	}
	defer f.Close()
	libs, _ := f.ImportedLibraries()
	for _, l := range libs {
		p, ok := libraryPackages[l]
		if !ok {
			return nil, &Error{Code: "unknown_library", Message: "the program needs " + l + ", which no Debian package is known for; name its package in debDepends in " + File, Usage: true}
		}
		need[p] = true
	}
	if syms, err := f.ImportedSymbols(); err == nil {
		for _, s := range syms {
			if strings.HasPrefix(s.Version, "GLIBC_") {
				if v := strings.TrimPrefix(s.Version, "GLIBC_"); versionLess(glibc, v) {
					glibc = v
				}
			}
		}
	}
	for _, l := range loadedLibraries {
		need[l] = true
	}
	var deps []string
	for p := range need {
		if p == "libc6" {
			continue
		}
		deps = append(deps, p)
	}
	sort.Strings(deps)
	deps = append([]string{"libc6 (>= " + glibc + ")"}, deps...)
	return append(deps, extra...), nil
}

func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// DebRecommends lists what the program uses when present.
var DebRecommends = []string{"mesa-vulkan-drivers | libvulkan-driver", "libx11-xcb1", "libxkbcommon-x11-0", "xdg-desktop-portal"}
