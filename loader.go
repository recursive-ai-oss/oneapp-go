package oneapp

import (
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// maxLocalResource is the largest local file a page may load, in bytes.
const maxLocalResource = 64 << 20

// pageResources is the resolver of a window's page: what the app's own
// function answers, else a local file. The page asks with the reference already
// resolved against its base address (HTML Standard, document base URL). With
// confine, a style sheet is read only from inside the program's folder.
func pageResources(app func(string) ([]byte, bool), confine bool) func(string) ([]byte, bool) {
	return func(ref string) ([]byte, bool) {
		if app != nil {
			if b, ok := app(ref); ok {
				return b, true
			}
		}
		path, ok := pagePath(runtime.GOOS, ref)
		if !ok || confine && strings.EqualFold(filepath.Ext(path), ".css") && !inResourceDir(path) {
			return nil, false
		}
		b, err := readBounded(path, maxLocalResource)
		return b, err == nil
	}
}

// inResourceDir reports whether path is inside the program's folder.
func inResourceDir(path string) bool {
	dir, err := ResourceDir()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// pagePath is localPath for a reference a page makes. On Windows a page may
// also name a file by its path, C:\dir\file, which a browser reads as a file
// address (URL Standard, Windows drive letters) although the reference reaches
// here as if "c" were a scheme.
func pagePath(goos, ref string) (string, bool) {
	if goos == "windows" && len(ref) > 2 && ref[1] == ':' && (ref[2] == '/' || ref[2] == '\\') &&
		('a' <= ref[0]|0x20 && ref[0]|0x20 <= 'z') {
		if i := strings.IndexAny(ref, "?#"); i >= 0 {
			ref = ref[:i]
		}
		// Resolving C:/... against the base percent-encodes it.
		if p, err := url.PathUnescape(ref); err == nil && ref[2] == '/' {
			ref = p
		}
		return filepath.FromSlash(ref), true
	}
	return localPath(ref)
}

// localPath returns the file a page reference names: a file: URL (RFC 8089),
// or a relative reference, which is looked up in the app's resource folder.
// Other schemes name no local file.
func localPath(ref string) (string, bool) {
	u, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	switch {
	case u.Scheme == "file":
		if u.Host != "" && u.Host != "localhost" {
			return "", false
		}
		p := u.Path
		// RFC 8089 appendix E.2: the slash before a drive letter is not part
		// of the path. A path without a drive stays rooted, on the current one.
		if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
		return filepath.FromSlash(p), p != ""
	case u.Scheme == "" && u.Host == "" && u.Path != "" && !strings.HasPrefix(u.Path, "/"):
		p := filepath.FromSlash(u.Path)
		if !filepath.IsLocal(p) {
			return "", false
		}
		full, err := ResourcePath(p)
		return full, err == nil
	}
	return "", false
}

// readBounded reads a regular file of at most limit bytes.
func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, &os.PathError{Op: "read", Path: path, Err: os.ErrInvalid}
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// assetFile reads a relative reference from the app's own files.
func assetFile(assets fs.FS, ref string) ([]byte, bool) {
	if assets == nil {
		return nil, false
	}
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return nil, false
	}
	name := strings.TrimPrefix(path.Clean(u.Path), "/")
	if !fs.ValidPath(name) {
		return nil, false
	}
	f, err := assets.Open(name)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxLocalResource+1))
	return b, err == nil && len(b) <= maxLocalResource
}
