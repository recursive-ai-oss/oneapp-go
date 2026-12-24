package update

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"strings"
)

// Limits of an update archive once unpacked; the archive itself is the one the
// signed manifest names.
const (
	maxArchiveEntries = 10000
	maxArchiveBytes   = 2 << 30
)

// The folders, inside the installation, that hold the files being unpacked and
// the ones being replaced.
const (
	newFolder = ".update-new"
	oldFolder = ".update-old"
)

// replaceFolder unpacks the checked download into dir and moves each file into
// place, keeping the file it replaces until the next start: Windows lets a
// running program be renamed but not overwritten. Any failure puts every file
// back. The archive must hold the program, named program.
func replaceFolder(dir, program, from string, f *manifest.File) (err error) {
	fail := func(err error) error { return fmt.Errorf("%w: %w", ErrInstall, err) }
	fresh, old := filepath.Join(dir, newFolder), filepath.Join(dir, oldFolder)
	for _, p := range []string{fresh, old} {
		if err := os.RemoveAll(p); err != nil {
			return fail(err)
		}
	}
	if err := os.Mkdir(fresh, 0o700); err != nil {
		return fail(err)
	}
	defer os.RemoveAll(fresh)
	archive := filepath.Join(fresh, "update.zip")
	if err := privateCopy(archive, from, f); err != nil {
		return fail(err)
	}
	files := filepath.Join(fresh, "files")
	names, err := unpack(archive, files)
	if err != nil {
		return fail(err)
	}
	has := false
	for _, n := range names {
		has = has || strings.EqualFold(n, program)
	}
	if !has {
		return fail(fmt.Errorf("the archive does not hold %s", program))
	}
	type move struct {
		name     string
		replaced bool
	}
	var done []move
	defer func() {
		if err == nil {
			return
		}
		for i := len(done) - 1; i >= 0; i-- {
			dst := filepath.Join(dir, done[i].name)
			_ = os.Remove(dst)
			if done[i].replaced {
				_ = os.Rename(filepath.Join(old, done[i].name), dst)
			}
		}
	}()
	for _, name := range names {
		dst, kept := filepath.Join(dir, name), filepath.Join(old, name)
		for _, p := range []string{filepath.Dir(dst), filepath.Dir(kept)} {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return fail(err)
			}
		}
		m := move{name: name}
		if st, serr := os.Lstat(dst); serr == nil {
			if !st.Mode().IsRegular() {
				return fail(fmt.Errorf("%s is not a file", name))
			}
			if err := os.Rename(dst, kept); err != nil {
				return fail(err)
			}
			m.replaced = true
		}
		done = append(done, m)
		if err := os.Rename(filepath.Join(files, name), dst); err != nil {
			return fail(err)
		}
	}
	return nil
}

// unpack writes the archive's files under into and returns their names. A name
// that would leave the folder, or be one of its own, is refused.
func unpack(archive, into string) ([]string, error) {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if len(r.File) > maxArchiveEntries {
		return nil, fmt.Errorf("the archive holds %d entries", len(r.File))
	}
	var names []string
	left := int64(maxArchiveBytes)
	for _, e := range r.File {
		if strings.HasSuffix(e.Name, "/") {
			continue
		}
		name := filepath.FromSlash(e.Name)
		first, _, _ := strings.Cut(e.Name, "/")
		if !filepath.IsLocal(name) || strings.ContainsAny(e.Name, `\:`) || strings.EqualFold(first, newFolder) || strings.EqualFold(first, oldFolder) || !e.Mode().IsRegular() {
			return nil, fmt.Errorf("the archive names %q", manifest.Clip(e.Name))
		}
		dst := filepath.Join(into, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		n, err := unpackFile(e, dst, left)
		if err != nil {
			return nil, err
		}
		left -= n
		names = append(names, name)
	}
	return names, nil
}

func unpackFile(e *zip.File, dst string, limit int64) (int64, error) {
	in, err := e.Open()
	if err != nil {
		return 0, err
	}
	defer in.Close()
	// O_EXCL also refuses a name the archive holds twice.
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, limit+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > limit {
		err = fmt.Errorf("the archive unpacks to more than %d bytes", int64(maxArchiveBytes))
	}
	return n, err
}

// packageFamily reads a package's family name, name_publisherhash, from the
// path of a program installed from it: the folder under WindowsApps is
// name_version_architecture_resource_publisherhash (package identity, MSIX
// documentation).
func packageFamily(exe string) string {
	parts := strings.FieldsFunc(exe, func(r rune) bool { return r == '\\' || r == '/' })
	for i := 0; i+1 < len(parts); i++ {
		if strings.EqualFold(parts[i], "WindowsApps") {
			id := strings.Split(parts[i+1], "_")
			if len(id) == 5 && id[0] != "" && id[4] != "" {
				return id[0] + "_" + id[4]
			}
		}
	}
	return ""
}
