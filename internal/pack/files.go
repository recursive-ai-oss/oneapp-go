package pack

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Limits on bundled files: one file, and all of them together. A helper
// program is tens of megabytes; these keep a typo (a whole home folder) from
// filling memory, since packages are assembled in memory.
const (
	maxBundledFile  = 512 << 20
	maxBundledTotal = 1 << 30
	maxBundledCount = 20000
)

// FileSpec is one entry of the "files" list in oneapp.json: something to
// carry in the package beside the program.
//
// Src is a file, a folder or a glob pattern (filepath.Match syntax; it matches
// within one folder level, with no "**"), written with forward slashes and
// relative to the project (an absolute path or one climbing out of the project
// with ".." works too, for a helper built elsewhere). Dst is where it goes, relative to the folder that
// holds the program: for one file it is the file's path (empty means the
// source's name, and a trailing "/" means "inside this folder"); for a folder
// or a glob it is the folder to put the files in (empty means the folder
// itself). Files keep their executable bit: a source with any execute bit is
// installed 0755, everything else 0644.
type FileSpec struct {
	Src string `json:"src"`
	Dst string `json:"dst,omitempty"`
}

// BundledFile is one resolved file ready to put in a package.
type BundledFile struct {
	// Path is the destination, slash separated, relative to the program's
	// folder; it never starts with "/" or contains "..".
	Path string
	// Data is the content.
	Data []byte
	// Mode is 0755 or 0644.
	Mode int64
}

// BundledFiles resolves the project's "files" list into the files to add to
// a package. Every format calls it: Linux packages put each file at Path
// beside the program, a web package beside app.wasm, and an MSIX package
// beside the .exe in the package root. reserved names files the format
// writes itself (such as the program), which a bundled file must not replace.
// The result is sorted by Path, so packages are reproducible.
func (p *Project) BundledFiles(reserved ...string) ([]BundledFile, error) {
	var out []BundledFile
	seen := map[string]string{}
	for _, r := range reserved {
		seen[r] = "the package itself"
	}
	var total int64
	add := func(src, dst string) error {
		if len(out) >= maxBundledCount {
			return projectErr("files_too_many", "\"files\" in %s gives more than %d files; narrow the list", File, maxBundledCount)
		}
		if prev, ok := seen[dst]; ok {
			return projectErr("files_conflict", "\"files\" puts %s at %s, which is already taken by %s; give it another dst", src, dst, prev)
		}
		seen[dst] = src
		st, err := os.Stat(src)
		if err != nil {
			return projectErr("files_missing", "file %s in \"files\" cannot be read: %v", src, err)
		}
		if st.Size() > maxBundledFile {
			return projectErr("file_too_large", "%s is larger than %d MiB", src, maxBundledFile>>20)
		}
		if total += st.Size(); total > maxBundledTotal {
			return projectErr("file_too_large", "\"files\" in %s adds up to more than %d MiB", File, maxBundledTotal>>20)
		}
		b, err := os.ReadFile(src)
		if err != nil {
			return projectErr("files_missing", "file %s in \"files\" cannot be read: %v", src, err)
		}
		mode := int64(0o644)
		if st.Mode()&0o111 != 0 {
			mode = 0o755
		}
		out = append(out, BundledFile{Path: dst, Data: b, Mode: mode})
		return nil
	}
	for i, f := range p.Files {
		if strings.TrimSpace(f.Src) == "" {
			return nil, projectErr("files_invalid", "files[%d] has no \"src\"; name a file, folder or pattern relative to the project", i)
		}
		dir := strings.HasSuffix(f.Dst, "/")
		dst := path.Clean(f.Dst)
		if f.Dst == "" {
			dst = "."
		}
		if dst != "." {
			if err := checkRelative(dst, "dst", i); err != nil {
				return nil, err
			}
		}
		src := filepath.FromSlash(f.Src)
		if !filepath.IsAbs(src) {
			src = filepath.Join(p.Dir, src)
		}
		if hasMeta(f.Src) {
			matches, err := filepath.Glob(src)
			if err != nil {
				return nil, projectErr("files_invalid", "files[%d] src %q is not a valid pattern: %v", i, f.Src, err)
			}
			if len(matches) == 0 {
				return nil, projectErr("files_missing", "files[%d] src %q matches no file; fix the pattern or remove the entry", i, f.Src)
			}
			sort.Strings(matches)
			for _, m := range matches {
				if err := p.addTree(m, path.Join(dst, filepath.Base(m)), add); err != nil {
					return nil, err
				}
			}
			continue
		}
		st, err := os.Stat(src)
		if err != nil {
			return nil, projectErr("files_missing", "files[%d] src %q does not exist; fix the path (relative to the project) or remove the entry", i, f.Src)
		}
		switch {
		case st.IsDir():
			if err := p.addTree(src, dst, add); err != nil {
				return nil, err
			}
		case dir || f.Dst == "":
			if err := add(src, path.Join(dst, filepath.Base(src))); err != nil {
				return nil, err
			}
		default:
			if err := add(src, dst); err != nil {
				return nil, err
			}
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Path < out[b].Path })
	return out, nil
}

// addTree adds src (a file, or every regular file under a folder) at dst.
func (p *Project) addTree(src, dst string, add func(src, dst string) error) error {
	st, err := os.Stat(src)
	if err != nil {
		return projectErr("files_missing", "%s cannot be read: %v", src, err)
	}
	if !st.IsDir() {
		return add(src, dst)
	}
	return filepath.WalkDir(src, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return projectErr("files_missing", "%s cannot be read: %v", name, err)
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil // links, devices and sockets are not packaged
		}
		rel, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		return add(name, path.Join(dst, filepath.ToSlash(rel)))
	})
}

func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[") }

// checkRelative rejects a path that is absolute or climbs out of its root.
func checkRelative(p, what string, i int) error {
	c := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if strings.HasPrefix(c, "/") || c == ".." || strings.HasPrefix(c, "../") || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return projectErr("files_invalid", "files[%d] %s %q must be a relative path with forward slashes and no \"..\"", i, what, p)
	}
	return nil
}
