package pack

import (
	"context"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// DocumentType is a kind of file the app opens, one per extension in
// oneapp.json's "documentTypes".
type DocumentType struct {
	// Extension is a dot and up to 16 letters or digits, such as ".note".
	Extension string `json:"extension"`
	// MimeType is type/subtype in lower case.
	MimeType string `json:"mimeType"`
	// Description is what a person sees for such a file; default ".ext file".
	Description string `json:"description,omitempty"`
	// Defines says the app introduces the media type: it is then registered
	// with the system and the app becomes its default. Default true for
	// application/x-... and application/vnd...., false for types the system
	// already knows, which the app is only offered for.
	Defines *bool `json:"defines,omitempty"`
	// Role is "Editor" (the default) or "Viewer": what a macOS bundle says the
	// app does with such a file.
	Role string `json:"role,omitempty"`
	// UTI is the Apple type identifier. Default "<id>.<extension>" for a type
	// the app defines. A type the system defines needs it unless it is a
	// common one (text, CSV, HTML, Markdown, JSON, XML, PDF, PNG, JPEG).
	UTI string `json:"uti,omitempty"`
}

func (d DocumentType) defines() bool {
	if d.Defines != nil {
		return *d.Defines
	}
	return strings.HasPrefix(d.MimeType, "application/x-") || strings.HasPrefix(d.MimeType, "application/vnd.")
}

var (
	extensionPattern = regexp.MustCompile(`^\.[A-Za-z0-9]{1,16}$`)
	// RFC 6838 section 4.2, lower case.
	mimePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]{0,126}/[a-z0-9][a-z0-9!#$&^_.+-]{0,126}$`)
	utiPattern  = regexp.MustCompile(`^[A-Za-z0-9.-]{1,255}$`)
)

func (p *Project) checkDocumentTypes() error {
	if len(p.DocumentTypes) > 64 {
		return projectErr("invalid_document_type", "%s declares more than 64 document types", File)
	}
	seen := map[string]bool{}
	for i := range p.DocumentTypes {
		d := &p.DocumentTypes[i]
		ext := strings.ToLower(d.Extension)
		if !extensionPattern.MatchString(d.Extension) || seen[ext] {
			return projectErr("invalid_document_type", "documentTypes[%d].extension %q must be a dot and up to 16 letters or digits, declared once", i, d.Extension)
		}
		seen[ext] = true
		if !mimePattern.MatchString(d.MimeType) {
			return projectErr("invalid_document_type", "documentTypes[%d].mimeType %q must be type/subtype in lower case", i, d.MimeType)
		}
		switch d.Role {
		case "":
			d.Role = "Editor"
		case "Editor", "Viewer":
		default:
			return projectErr("invalid_document_type", "documentTypes[%d].role %q must be Editor or Viewer", i, d.Role)
		}
		if d.UTI != "" && !utiPattern.MatchString(d.UTI) {
			return projectErr("invalid_document_type", "documentTypes[%d].uti %q must be letters, digits, dots and hyphens", i, d.UTI)
		}
		if d.Description == "" {
			d.Description = d.Extension + " file"
		}
	}
	return nil
}

var schemePattern = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,63}$`)

// schemeType is the media type a desktop entry claims a URL scheme with
// (Desktop Entry Specification).
const schemeType = "x-scheme-handler/"

// checkURLSchemes folds the schemes to lower case (RFC 3986 3.1) and refuses
// those that belong to the programs a person chose for them.
func (p *Project) checkURLSchemes() error {
	if len(p.URLSchemes) > 16 {
		return projectErr("invalid_url_scheme", "%s names more than 16 URL schemes", File)
	}
	for i, s := range p.URLSchemes {
		s = strings.ToLower(s)
		switch {
		case !schemePattern.MatchString(s):
			return projectErr("invalid_url_scheme", "URL scheme %q must be a letter followed by letters, digits and + - .", s)
		case s == "http" || s == "https" || s == "file" || s == "mailto":
			return projectErr("invalid_url_scheme", "URL scheme %q belongs to the program a person chose for it", s)
		}
		p.URLSchemes[i] = s
	}
	return nil
}

// mimeTypes returns the desktop entry's MimeType values and those the app defines.
func (p *Project) mimeTypes() (all, defined []string) {
	for _, d := range p.DocumentTypes {
		if !slices.Contains(all, d.MimeType) {
			all = append(all, d.MimeType)
		}
		if d.defines() && !slices.Contains(defined, d.MimeType) {
			defined = append(defined, d.MimeType)
		}
	}
	for _, s := range p.URLSchemes {
		if !slices.Contains(all, schemeType+s) {
			all = append(all, schemeType+s)
		}
	}
	return all, defined
}

// mimePackage is the shared-mime-info source file for the types the app
// defines (Shared MIME-info Database, "The source XML files"); nil when it
// defines none.
func (p *Project) mimePackage() []byte {
	_, defined := p.mimeTypes()
	if len(defined) == 0 {
		return nil
	}
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<mime-info xmlns=\"http://www.freedesktop.org/standards/shared-mime-info\">\n")
	for _, m := range defined {
		i := slices.IndexFunc(p.DocumentTypes, func(d DocumentType) bool { return d.MimeType == m })
		b.WriteString("  <mime-type type=\"" + esc(m) + "\">\n    <comment>" + esc(p.DocumentTypes[i].Description) + "</comment>\n")
		for _, d := range p.DocumentTypes {
			if d.MimeType == m {
				b.WriteString("    <glob pattern=\"*" + esc(d.Extension) + "\"/>\n")
			}
		}
		b.WriteString("  </mime-type>\n")
	}
	b.WriteString("</mime-info>\n")
	return []byte(b.String())
}

func mimePackagePath(id string) string {
	return filepath.Join(DataHome(), "mime", "packages", id+".xml")
}

// configHome is the XDG base directory for user configuration.
func configHome() string {
	if v := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(v) {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config")
}

// registerDocuments writes the user's MIME package, rebuilds the databases and
// makes the app the default for the types it defines. An empty xmlData removes
// the package.
func registerDocuments(ctx context.Context, id string, xmlData []byte, all, defined []string) error {
	path := mimePackagePath(id)
	changed := false
	if len(xmlData) > 0 {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := replaceFile(path, xmlData, 0o644); err != nil {
			return err
		}
		changed = true
	} else if os.Remove(path) == nil {
		changed = true
	}
	if changed {
		runIfPresent(ctx, "update-mime-database", filepath.Join(DataHome(), "mime"))
	}
	if changed || len(all) > 0 {
		runIfPresent(ctx, "update-desktop-database", filepath.Join(DataHome(), "applications"))
	}
	// The app is the one handler of its own schemes, as of the types it defines.
	for _, t := range all {
		if strings.HasPrefix(t, schemeType) {
			defined = append(slices.Clip(defined), t)
		}
	}
	return setDefaults(id+".desktop", defined)
}

// runIfPresent runs a desktop database tool; a system without it reads the
// source files itself or has no use for them.
func runIfPresent(ctx context.Context, name, arg string) {
	if path, err := exec.LookPath(name); err == nil {
		exec.CommandContext(ctx, path, arg).Run()
	}
}

// setDefaults makes desktop the user's default for exactly the given types in
// mimeapps.list (Association Between MIME Types and Applications, "Default
// Application"), leaving every other line as it was.
func setDefaults(desktop string, types []string) error {
	path := filepath.Join(configHome(), "mimeapps.list")
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	next := editDefaults(string(old), desktop, types)
	if next == string(old) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return replaceFile(path, []byte(next), 0o644)
}

func editDefaults(text, desktop string, types []string) string {
	var out []string
	group, added := "", false
	add := func() {
		for _, t := range types {
			out = append(out, t+"="+desktop)
		}
		added = true
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			group = trimmed
			out = append(out, line)
			if group == "[Default Applications]" && !added {
				add()
			}
			continue
		}
		if k, v, ok := strings.Cut(trimmed, "="); ok && group == "[Default Applications]" {
			if slices.Contains(types, strings.TrimSpace(k)) {
				continue // replaced by the line added above
			}
			// A default that names this app for a type it no longer defines goes.
			if strings.TrimSuffix(strings.TrimSpace(v), ";") == desktop {
				continue
			}
		}
		out = append(out, line)
	}
	if !added && len(types) > 0 {
		out = append(out, "[Default Applications]")
		add()
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}
