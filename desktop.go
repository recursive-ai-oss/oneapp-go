package oneapp

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"recursiveai.org/go/oneplatform/shell"
)

// DesktopServices says whether what an app asks the system to remember (its
// login entry, the file types and links it takes, recent documents, links it
// opens) reaches the machine.
type DesktopServices uint8

const (
	// DesktopServicesAuto uses the system, and stand-ins when the app is
	// headless.
	DesktopServicesAuto DesktopServices = iota
	// DesktopServicesSimulated keeps everything in memory.
	DesktopServicesSimulated
	// DesktopServicesReal uses the system even when the app is headless.
	DesktopServicesReal
)

// WithDesktopServices chooses between the system and stand-ins.
func WithDesktopServices(s DesktopServices) Option {
	return appOption(func(c *config) { c.desktopSpec.services = s })
}

// DocumentType is a kind of file an app opens.
type DocumentType struct {
	Extension   string // with its dot, ".note"
	MediaType   string // "application/x-note"
	Description string // shown by file managers
}

// WithDocumentTypes declares the files the app opens, for
// [App.RegisterDocumentTypes].
func WithDocumentTypes(types ...DocumentType) Option {
	return appOption(func(c *config) { c.desktopSpec.types = append(c.desktopSpec.types, types...) })
}

type desktopConfig struct {
	services DesktopServices
	types    []DocumentType
}

// desktopState is what the stand-ins remember.
type desktopState struct {
	autostart   bool
	permissions map[Permission]PermissionStatus
}

// simulatedServices reports whether the app keeps desktop requests in memory.
func (a *App) simulatedServices() bool {
	s := a.cfg.desktopSpec.services
	return s == DesktopServicesSimulated || s == DesktopServicesAuto && a.cfg.Headless
}

// CanAutostart reports whether the app can ask to be started at login.
func (a *App) CanAutostart() bool {
	return a.simulatedServices() || runtime.GOOS == "linux" || runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// AutostartEnabled reports whether a login entry of this app exists.
func (a *App) AutostartEnabled() (bool, error) {
	if a.simulatedServices() {
		return a.standIn.autostart, nil
	}
	return shell.AutostartEnabled(a.cfg.ID)
}

// EnableAutostart starts this program, with args, when the user logs in,
// replacing an earlier entry.
func (a *App) EnableAutostart(args ...string) error {
	if a.simulatedServices() {
		a.standIn.autostart = true
		return nil
	}
	// The desktop library quotes the line as each system reads it, and starts
	// an AppImage by its own file.
	return shell.EnableAutostart(shell.Autostart{ID: a.cfg.ID, Name: a.cfg.Title, Args: args})
}

// DisableAutostart removes the login entry; removing none is not an error.
func (a *App) DisableAutostart() error {
	if a.simulatedServices() {
		a.standIn.autostart = false
		return nil
	}
	return shell.DisableAutostart(a.cfg.ID)
}

// commandLine is the program and args as an Exec value (Desktop Entry
// Specification, "The Exec key").
func commandLine(args []string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("oneapp: %w", err)
	}
	// An AppImage runs from a mount that is gone after it exits.
	if img := os.Getenv("APPIMAGE"); img != "" {
		exe = img
	}
	var b strings.Builder
	for i, s := range append([]string{exe}, args...) {
		if strings.ContainsAny(s, "\r\n\x00") {
			return "", fmt.Errorf("%w: a line break in a command", ErrOutOfRange)
		}
		if i > 0 {
			b.WriteByte(' ')
		}
		s = strings.ReplaceAll(s, "%", "%%")
		if s != "" && !strings.ContainsAny(s, " \t\"'\\><~|&;$*?#()`") {
			b.WriteString(s)
			continue
		}
		// Quoting escapes these four, and the value is then escaped again as a
		// string, which doubles each backslash.
		q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(s)
		b.WriteString(`"` + strings.ReplaceAll(q, `\`, `\\`) + `"`)
	}
	return b.String(), nil
}

// On Windows the app's registrations and recent documents are the desktop
// library's, in the user's part of the registry and the shell's recent list.
func onWindows() bool { return runtime.GOOS == "windows" }

// Where the system keeps the recent documents itself, they are the desktop
// library's; elsewhere the app writes the desktop's bookmark file.
func systemKeepsRecent() bool { return onWindows() || runtime.GOOS == "darwin" }

// linuxDesktop returns the data and configuration folders registrations go to,
// or an error matching shell.ErrUnavailable where the app cannot register.
func linuxDesktop() (data, config string, err error) {
	if runtime.GOOS != "linux" {
		return "", "", &shellUnavailable{"registration at run time is for Linux and Windows; an installer registers elsewhere"}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("oneapp: %w", err)
	}
	dir := func(env, rest string) string {
		if d := os.Getenv(env); filepath.IsAbs(d) {
			return d
		}
		return filepath.Join(home, rest)
	}
	return dir("XDG_DATA_HOME", ".local/share"), dir("XDG_CONFIG_HOME", ".config"), nil
}

// CanRegister reports whether the app can register file types and link schemes
// while it runs.
func (a *App) CanRegister() bool {
	return a.simulatedServices() || runtime.GOOS == "linux" || onWindows()
}

func (a *App) fileID() (string, error) {
	id := a.cfg.ID
	if id == "" || strings.ContainsAny(id, "/\\\r\n\x00;=") || strings.HasPrefix(id, ".") {
		return "", fmt.Errorf("oneapp: the app id %q cannot name a file", id)
	}
	return id, nil
}

var (
	schemeName = regexp.MustCompile(`^[a-z][a-z0-9+.-]{0,63}$`)
	mediaName  = regexp.MustCompile(`^[a-z0-9.+-]{1,64}/[a-z0-9.+-]{1,128}$`)
)

// writeEntry writes a desktop entry that hands this program the given types.
func (a *App) writeEntry(path string, types []string) error {
	line, err := commandLine(nil)
	if err != nil {
		return err
	}
	name := strings.NewReplacer("\n", " ", "\r", " ", `\`, `\\`).Replace(a.cfg.Title)
	entry := "[Desktop Entry]\nType=Application\nName=" + name + "\nExec=" + line + " %U\nNoDisplay=true\nMimeType=" +
		strings.Join(types, ";") + ";\n"
	return writeDesktopFile(path, []byte(entry))
}

func writeDesktopFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("oneapp: %w", err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("oneapp: %w", err)
	}
	return nil
}

func remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("oneapp: %w", err)
	}
	return nil
}

// RegisterURLSchemes makes this program the user's opener of the schemes given
// to [WithURLSchemes].
func (a *App) RegisterURLSchemes() error { return a.setSchemes(true) }

// UnregisterURLSchemes takes back what RegisterURLSchemes wrote.
func (a *App) UnregisterURLSchemes() error { return a.setSchemes(false) }

func (a *App) setSchemes(on bool) error {
	if a.simulatedServices() {
		return nil
	}
	if onWindows() {
		return a.setSchemesWindows(on)
	}
	data, config, err := linuxDesktop()
	if err != nil {
		return err
	}
	id, err := a.fileID()
	if err != nil {
		return err
	}
	var types []string
	for _, s := range a.cfg.integration.schemes {
		s = strings.ToLower(s)
		if !schemeName.MatchString(s) {
			return fmt.Errorf("oneapp: %q is not a scheme", s)
		}
		types = append(types, "x-scheme-handler/"+s)
	}
	file := id + ".urls.desktop"
	path := filepath.Join(data, "applications", file)
	if on && len(types) > 0 {
		if err := a.writeEntry(path, types); err != nil {
			return err
		}
	} else if err := remove(path); err != nil {
		return err
	}
	return setDefaults(filepath.Join(config, "mimeapps.list"), file, types, on)
}

func (a *App) setSchemesWindows(on bool) error {
	id, err := a.fileID()
	if err != nil {
		return err
	}
	for _, s := range a.cfg.integration.schemes {
		if on {
			err = shell.RegisterURLScheme(shell.URLScheme{Scheme: s, AppID: id, Name: a.cfg.Title})
		} else {
			err = shell.UnregisterURLScheme(id, s)
		}
		if err != nil {
			return fmt.Errorf("oneapp: %w", err)
		}
	}
	return nil
}

const maxDesktopFile = 4 << 20

func readDesktopFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("oneapp: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxDesktopFile+1))
	if err != nil || len(b) > maxDesktopFile {
		return nil, fmt.Errorf("oneapp: %s cannot be read", path)
	}
	return b, nil
}

// setDefaults rewrites the [Default Applications] group of mimeapps.list (MIME
// Applications Associations specification), leaving other programs' lines.
func setDefaults(path, file string, types []string, on bool) error {
	b, err := readDesktopFile(path)
	if err != nil || (b == nil && !on) {
		return err
	}
	const group = "[Default Applications]"
	var out []string
	in := false
	at := -1
	for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			in = t == group
		}
		key, value, ok := strings.Cut(t, "=")
		if in && ok {
			ours := strings.TrimSuffix(strings.TrimSpace(value), ";") == file
			if ours || on && slices.Contains(types, strings.TrimSpace(key)) {
				continue
			}
		}
		if line != "" || len(out) > 0 {
			out = append(out, line)
		}
		if t == group {
			at = len(out)
		}
	}
	if on {
		if at < 0 {
			out = append(out, group)
			at = len(out)
		}
		var add []string
		for _, t := range types {
			add = append(add, t+"="+file)
		}
		out = slices.Insert(out, at, add...)
	}
	return writeDesktopFile(path, []byte(strings.Join(out, "\n")+"\n"))
}

// RegisterDocumentTypes tells the desktop about the types given to
// [WithDocumentTypes] and that this program opens them.
func (a *App) RegisterDocumentTypes() error { return a.setTypes(true) }

// UnregisterDocumentTypes takes back what RegisterDocumentTypes wrote.
func (a *App) UnregisterDocumentTypes() error { return a.setTypes(false) }

func (a *App) setTypes(on bool) error {
	if a.simulatedServices() {
		return nil
	}
	if onWindows() {
		return a.setTypesWindows(on)
	}
	data, _, err := linuxDesktop()
	if err != nil {
		return err
	}
	id, err := a.fileID()
	if err != nil {
		return err
	}
	entry := filepath.Join(data, "applications", id+".documents.desktop")
	pkg := filepath.Join(data, "mime", "packages", id+".xml")
	if !on || len(a.cfg.desktopSpec.types) == 0 {
		return errors.Join(remove(entry), remove(pkg))
	}
	var types []string
	var x strings.Builder
	x.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<mime-info xmlns=\"http://www.freedesktop.org/standards/shared-mime-info\">\n")
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	for _, t := range a.cfg.desktopSpec.types {
		if !mediaName.MatchString(t.MediaType) || !strings.HasPrefix(t.Extension, ".") || strings.ContainsAny(t.Extension, "/\\*?[]\n") {
			return fmt.Errorf("oneapp: invalid document type %q %q", t.Extension, t.MediaType)
		}
		types = append(types, t.MediaType)
		fmt.Fprintf(&x, " <mime-type type=\"%s\">\n  <comment>%s</comment>\n  <glob pattern=\"*%s\"/>\n </mime-type>\n",
			t.MediaType, esc(t.Description), esc(t.Extension))
	}
	x.WriteString("</mime-info>\n")
	if err := writeDesktopFile(pkg, []byte(x.String())); err != nil {
		return err
	}
	return a.writeEntry(entry, types)
}

func (a *App) setTypesWindows(on bool) error {
	id, err := a.fileID()
	if err != nil {
		return err
	}
	r := shell.DocumentTypes{AppID: id, Name: a.cfg.Title}
	for _, t := range a.cfg.desktopSpec.types {
		r.Types = append(r.Types, shell.DocumentType{Extension: t.Extension, MIMEType: t.MediaType, Description: t.Description})
	}
	if on && len(r.Types) > 0 {
		err = shell.RegisterDocumentTypes(r)
	} else {
		err = shell.UnregisterDocumentTypes(id)
	}
	if err != nil {
		return fmt.Errorf("oneapp: %w", err)
	}
	return nil
}

// The recently used list of the desktop (Desktop Bookmark Specification).
const xbelHead = `<?xml version="1.0" encoding="UTF-8"?>
<xbel version="1.0" xmlns:bookmark="http://www.freedesktop.org/standards/desktop-bookmarks" xmlns:mime="http://www.freedesktop.org/standards/shared-mime-info">
</xbel>
`

var bookmarkBlock = regexp.MustCompile(`(?s)[ \t]*<bookmark\s[^>]*?(/>|>.*?</bookmark>)\n?`)

// AddRecentDocument puts a file on the desktop's list of recent documents.
// mediaType may be empty. On Windows the list is the shell's and the app's
// jump list, which go by the file alone and leave out temporary folders. On
// macOS it is the app's own recent documents, kept by AppKit; call it on the
// UI goroutine.
func (a *App) AddRecentDocument(path, mediaType string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("oneapp: %w", err)
	}
	if _, err := os.Stat(abs); err != nil {
		return fmt.Errorf("oneapp: %w", err)
	}
	if systemKeepsRecent() {
		if a.simulatedServices() {
			return nil
		}
		if err := shell.AddRecentDocument(abs, mediaType, a.cfg.ID); err != nil {
			return fmt.Errorf("oneapp: %w", err)
		}
		return nil
	}
	if mediaType == "" {
		mediaType, _, _ = strings.Cut(mime.TypeByExtension(filepath.Ext(abs)), ";")
	}
	if !mediaName.MatchString(mediaType) {
		mediaType = "application/octet-stream"
	}
	href := (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
	now := time.Now().UTC().Format(time.RFC3339)
	var b strings.Builder
	xml.EscapeText(&b, []byte(href))
	var id strings.Builder
	xml.EscapeText(&id, []byte(a.cfg.ID))
	block := fmt.Sprintf(` <bookmark href="%s" added="%s" modified="%[2]s" visited="%[2]s">
  <info><metadata owner="http://freedesktop.org">
   <mime:mime-type type="%s"/>
   <bookmark:applications><bookmark:application name="%s" exec="'%[4]s %%u'" modified="%[2]s" count="1"/></bookmark:applications>
  </metadata></info>
 </bookmark>
`, b.String(), now, mediaType, id.String())
	return a.editRecent(func(doc string) string {
		doc = bookmarkBlock.ReplaceAllStringFunc(doc, func(m string) string {
			if strings.Contains(m, `href="`+b.String()+`"`) {
				return ""
			}
			return m
		})
		return strings.Replace(doc, "</xbel>", block+"</xbel>", 1)
	})
}

// ClearRecentDocuments takes this app's entries off the list, and no one
// else's.
func (a *App) ClearRecentDocuments() error {
	if systemKeepsRecent() {
		if a.simulatedServices() {
			return nil
		}
		if err := shell.ClearRecentDocuments(a.cfg.ID); err != nil {
			return fmt.Errorf("oneapp: %w", err)
		}
		return nil
	}
	var id strings.Builder
	xml.EscapeText(&id, []byte(a.cfg.ID))
	mine := `<bookmark:application name="` + id.String() + `"`
	return a.editRecent(func(doc string) string {
		return bookmarkBlock.ReplaceAllStringFunc(doc, func(m string) string {
			// An entry another program also lists stays.
			if strings.Contains(m, mine) && strings.Count(m, "<bookmark:application ") == 1 {
				return ""
			}
			return m
		})
	})
}

func (a *App) editRecent(edit func(string) string) error {
	if a.simulatedServices() {
		return nil
	}
	data, _, err := linuxDesktop()
	if err != nil {
		return err
	}
	path := filepath.Join(data, "recently-used.xbel")
	b, err := readDesktopFile(path)
	if err != nil {
		return err
	}
	doc := string(b)
	if strings.TrimSpace(doc) == "" {
		doc = xbelHead
	}
	if !strings.Contains(doc, "</xbel>") {
		return fmt.Errorf("oneapp: %s is not a bookmark file", path)
	}
	out := edit(doc)
	if err := writeDesktopFile(path+".new", []byte(out)); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}

// autostartVerb drives the login entry of an app on stand-ins. A real
// desktop's entries are never touched by the harness.
func autostartVerb() *verb {
	return &verb{name: "autostart", doc: "Login start of an app on stand-ins: status, enable or disable.",
		args: []argSpec{{"action", kString, "status (default), enable or disable"}},
		run: func(c *call) (any, error) {
			action, err := c.str("action", "status")
			if err != nil {
				return nil, err
			}
			if !c.app.simulatedServices() {
				if action != "status" {
					return nil, vErr(codeUnavailable, "the harness does not change a real desktop's login entries")
				}
			}
			switch action {
			case "enable":
				c.app.standIn.autostart = true
			case "disable":
				c.app.standIn.autostart = false
			case "status":
			default:
				return nil, vErr(codeInvalid, "action must be status, enable or disable")
			}
			on, err := c.app.AutostartEnabled()
			if err != nil {
				return nil, err
			}
			state := "disabled"
			if on {
				state = "enabled"
			}
			return map[string]any{"state": state}, nil
		}}
}
