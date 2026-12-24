package oneapp

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Document is a file the system gave the app: by "Open with", a double click
// or a launch argument. Its name and contents come from outside the app; check
// them as any input.
type Document struct {
	// Path is the file's absolute path.
	Path string
	// Name is the file's name without its folder.
	Name string
}

// WithDocumentHandler makes launch arguments that are existing files (paths or
// file: addresses) documents and hands each to fn on the UI goroutine: at
// start once the main window is open, and, with WithSingleInstance, when a
// later launch passes files on. Declare the types in oneapp.json
// ("documentTypes") so the system offers the app for them.
func WithDocumentHandler(fn func(*App, Document)) Option {
	return appOption(func(c *config) { c.OnDocument = fn })
}

// maxDocuments bounds the files one launch may hand over.
const maxDocuments = 256

// documentPath resolves a launch argument that names an existing file.
func documentPath(arg string) (string, bool) {
	if arg == "" || strings.HasPrefix(arg, "-") {
		return "", false
	}
	// RFC 8089: file:///path, or file://localhost/path.
	if strings.HasPrefix(arg, "file:") {
		u, err := url.Parse(arg)
		if err != nil || (u.Host != "" && u.Host != "localhost") {
			return "", false
		}
		arg = filepath.FromSlash(u.Path)
	}
	p, err := filepath.Abs(arg)
	if err != nil {
		return "", false
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	return p, true
}

// handoverArgs makes the file arguments absolute, since the running copy that
// receives them has another working directory.
func handoverArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if p, ok := documentPath(a); ok {
			a = p
		}
		out[i] = a
	}
	return out
}

// openDocuments delivers the files among args.
func (a *App) openDocuments(args []string) {
	if a.cfg.OnDocument == nil {
		return
	}
	n := 0
	for _, arg := range args {
		if p, ok := documentPath(arg); ok && n < maxDocuments {
			n++
			a.cfg.OnDocument(a, Document{Path: p, Name: filepath.Base(p)})
		}
	}
}
