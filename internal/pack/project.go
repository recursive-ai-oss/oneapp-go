package pack

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/png" // icons are PNG files; the header gives their size
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// File is the name of the project file, in the project's folder.
const File = "oneapp.json"

// Project is a program's identity, read from oneapp.json. Only ID is
// required to install; a deb also needs Maintainer.
type Project struct {
	// ID is the reverse-DNS application id: the desktop entry and icon file
	// name and the window class.
	ID string `json:"id"`
	// Name is the entry's Name and the AppImage file name; default the id.
	Name string `json:"name,omitempty"`
	// Comment is the entry's Comment and the deb's one-line description.
	Comment string `json:"comment,omitempty"`
	// Categories is the entry's Categories value, such as "Utility;".
	Categories string `json:"categories,omitempty"`
	// Icon is a PNG or SVG file, relative to the project.
	Icon string `json:"icon,omitempty"`
	// Version is the package version; default 1.0.0.
	Version string `json:"version,omitempty"`
	// Maintainer is the deb's Maintainer, "Name <address>".
	Maintainer string `json:"maintainer,omitempty"`
	// PackageName is the deb package name; default the id's last element, lower case.
	PackageName string `json:"packageName,omitempty"`
	// Description is extra paragraphs of the deb description.
	Description string `json:"description,omitempty"`
	// Homepage is the deb's Homepage.
	Homepage string `json:"homepage,omitempty"`
	// License is the copyright file's license line; default "see the project".
	License string `json:"license,omitempty"`
	// DebSection is the deb's Section; default utils.
	DebSection string `json:"debSection,omitempty"`
	// DebDepends lists extra deb dependencies.
	DebDepends []string `json:"debDepends,omitempty"`
	// Publisher is the Windows package publisher, "CN=Name"; it must equal the
	// subject of the certificate that signs the package.
	Publisher string `json:"publisher,omitempty"`
	// Certificate is a PFX file for signing, relative to the project;
	// CertificateThumbprint names one in the Windows store instead. The
	// certificate's password never comes from the project.
	Certificate           string `json:"certificate,omitempty"`
	CertificateThumbprint string `json:"certificateThumbprint,omitempty"`
	// TimestampURL is an RFC 3161 timestamp service for signatures.
	TimestampURL string `json:"timestampUrl,omitempty"`
	// Web is the folder of static files (the page, styles, images) a web
	// package copies beside the program; default "web". Without an index.html
	// there, the package gets a page that only starts the program.
	Web string `json:"web,omitempty"`
	// Files lists extra files to carry in the package beside the program, such
	// as a helper binary; see FileSpec.
	Files []FileSpec `json:"files,omitempty"`
	// SignIdentity is the codesign identity of a macOS bundle; empty signs
	// ad hoc.
	SignIdentity string `json:"signIdentity,omitempty"`
	// URLSchemes are the app's own URL schemes, such as "notes": packages and
	// installs declare the app as their handler. The program names the same
	// ones with oneapp.WithURLSchemes to receive the links.
	URLSchemes []string `json:"urlSchemes,omitempty"`
	// LocationUsage says why the app wants the machine's position. A macOS
	// bundle needs it: the system shows it when it asks the person, and
	// refuses without asking where it is missing.
	LocationUsage string `json:"locationUsage,omitempty"`
	// CameraUsage and MicrophoneUsage say why the app wants the camera and
	// the microphone. A macOS bundle needs the one for each it asks for: the
	// system shows the sentence with its question, and ends a program that asks
	// without it.
	CameraUsage     string `json:"cameraUsage,omitempty"`
	MicrophoneUsage string `json:"microphoneUsage,omitempty"`
	// DocumentTypes are the kinds of file the app opens.
	DocumentTypes []DocumentType `json:"documentTypes,omitempty"`
	// UpdateURL is the address of the signed update manifest; with it the
	// build writes the version, id, address and key into the program.
	UpdateURL string `json:"updateUrl,omitempty"`
	// UpdateKey is the public key `oneapp update-key` printed.
	UpdateKey string `json:"updateKey,omitempty"`
	// UpdateMinVersion is the oldest version that may update in place.
	UpdateMinVersion string `json:"updateMinVersion,omitempty"`
	// Main is the package to build, relative to the project; default ".".
	Main string `json:"main,omitempty"`

	// Dir is the project folder (set by Load, not read from the file).
	Dir string `json:"-"`
}

// Error is a failure with a stable code and a message that names the fix. Its
// Usage field tells the command to exit with the "bad usage" status (the
// project needs a change) instead of the "tool failed" one.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Usage   bool   `json:"-"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func projectErr(code, format string, a ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...), Usage: true}
}

var (
	idPattern      = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)+$`)
	versionPattern = regexp.MustCompile(`^[0-9][A-Za-z0-9.+~:-]*$`)
	debNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)
)

// maxProjectFile bounds oneapp.json; a larger file is not a project file.
const maxProjectFile = 1 << 20

// Load reads the project in dir (a folder holding oneapp.json) and applies
// the defaults. A path to the file itself works too.
func Load(dir string) (*Project, error) {
	if st, err := os.Stat(dir); err != nil {
		return nil, projectErr("project_not_found", "%s does not exist; give the project folder", dir)
	} else if !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, File))
	if err != nil {
		return nil, projectErr("project_file_missing", "%s has no %s; add one with at least {\"id\": \"org.example.app\"}", dir, File)
	}
	defer f.Close()
	dec := json.NewDecoder(&limitedReader{r: f, n: maxProjectFile})
	dec.DisallowUnknownFields()
	var p Project
	if err := dec.Decode(&p); err != nil {
		return nil, projectErr("project_file_invalid", "%s: %v", filepath.Join(dir, File), err)
	}
	p.Dir = dir
	if !idPattern.MatchString(p.ID) {
		return nil, projectErr("invalid_id", "id %q must be reverse-DNS, such as org.example.app (letters, digits, - and _ between dots)", p.ID)
	}
	// A release pipeline sets these without editing the project.
	for env, field := range map[string]*string{"ONEAPP_VERSION": &p.Version, "ONEAPP_UPDATE_URL": &p.UpdateURL, "ONEAPP_UPDATE_PUBLIC_KEY": &p.UpdateKey} {
		if v := os.Getenv(env); v != "" {
			*field = v
		}
	}
	if p.Name == "" {
		p.Name = p.ID
	}
	if p.Comment == "" {
		p.Comment = p.Name
	}
	if p.Version == "" {
		p.Version = "1.0.0"
	}
	if !versionPattern.MatchString(p.Version) {
		return nil, projectErr("invalid_version", "version %q must start with a digit and use only letters, digits and . + ~ - : (Debian Policy 5.6.12)", p.Version)
	}
	if p.PackageName == "" {
		last := p.ID[strings.LastIndex(p.ID, ".")+1:]
		p.PackageName = strings.ToLower(last)
	}
	if !debNamePattern.MatchString(p.PackageName) {
		return nil, projectErr("invalid_package_name", "packageName %q must be lower case letters, digits and + - . (at least two characters, starting with a letter or digit)", p.PackageName)
	}
	if err := p.checkURLSchemes(); err != nil {
		return nil, err
	}
	if err := p.checkDocumentTypes(); err != nil {
		return nil, err
	}
	if err := p.checkUpdate(); err != nil {
		return nil, err
	}
	if p.Main == "" {
		p.Main = "."
	}
	if p.DebSection == "" {
		p.DebSection = "utils"
	}
	if p.License == "" {
		p.License = "see the project"
	}
	return &p, nil
}

type limitedReader struct {
	r io.Reader
	n int64
}

func (l *limitedReader) Read(b []byte) (int, error) {
	if l.n <= 0 {
		return 0, errors.New("the file is larger than 1 MiB")
	}
	if int64(len(b)) > l.n {
		b = b[:l.n]
	}
	n, err := l.r.Read(b)
	l.n -= int64(n)
	return n, err
}

// IconInfo describes the project's icon file.
type IconInfo struct {
	// Path is the absolute path of the file.
	Path string
	// SVG is true for an .svg icon.
	SVG bool
	// Width and Height are the PNG's size; zero for an SVG.
	Width, Height int
}

// LoadIcon locates and measures the icon. A project with no icon returns nil.
func (p *Project) LoadIcon() (*IconInfo, error) {
	if p.Icon == "" {
		return nil, nil
	}
	path := p.Icon
	if !filepath.IsAbs(path) {
		path = filepath.Join(p.Dir, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, projectErr("icon_missing", "icon %s cannot be read; fix \"icon\" in %s", p.Icon, File)
	}
	defer f.Close()
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		return &IconInfo{Path: path, SVG: true}, nil
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, projectErr("icon_invalid", "icon %s is not a PNG or SVG file: %v", p.Icon, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 {
		return nil, projectErr("icon_invalid", "icon %s is %dx%d; use a square PNG between 1 and 8192 pixels", p.Icon, cfg.Width, cfg.Height)
	}
	return &IconInfo{Path: path, Width: cfg.Width, Height: cfg.Height}, nil
}
