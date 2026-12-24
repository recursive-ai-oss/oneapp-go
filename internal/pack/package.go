package pack

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PackageOptions says what to make.
type PackageOptions struct {
	// Dir is the project folder.
	Dir string
	// Format is "deb", "appimage" or "web".
	Format string
	// Output is the folder for the file; default the current folder.
	Output string
	// RID is linux-x64 or linux-arm64; default this machine's.
	RID string
	// Signing is the Windows signing settings of the flags.
	Signing SigningFlags
	// Debug builds with the development harness; otherwise a release build.
	Debug bool
	// Mac holds the settings of the "app" and "dmg" formats.
	Mac MacOptions
	// Manifest writes or extends a signed update.json beside the package.
	Manifest ManifestOptions
}

// PackageResult is what Package made.
type PackageResult struct {
	Format string `json:"format"`
	File   string `json:"file,omitempty"`
	// Folder, Files and Entry describe a web package: the site folder, how
	// many files it holds and the page to open.
	Folder  string   `json:"folder,omitempty"`
	Files   int      `json:"files,omitempty"`
	Entry   string   `json:"entry,omitempty"`
	Size    int64    `json:"size"`
	Package string   `json:"package"`
	Version string   `json:"version"`
	Depends []string `json:"depends,omitempty"`
	// Publisher, Signed and Timestamped describe an MSIX package; the two
	// flags are the strings "true" and "false".
	Publisher   string `json:"publisher,omitempty"`
	Signed      string `json:"signed,omitempty"`
	Timestamped string `json:"timestamped,omitempty"`
	// Notes are advice for the person running the tool (printed to standard
	// error), such as an unsigned package.
	Notes []string `json:"-"`
	// Manifest is the update.json written, when one was asked for.
	Manifest string `json:"manifest,omitempty"`
}

// goArch maps a runtime identifier to GOARCH.
func goArch(rid string) (string, error) {
	switch rid {
	case "", "linux-x64", "linux-amd64":
		if rid == "" {
			return hostArch(), nil
		}
		return "amd64", nil
	case "linux-arm64":
		return "arm64", nil
	}
	return "", &Error{Code: "invalid_rid", Message: "rid " + rid + " is not supported; use linux-x64 or linux-arm64", Usage: true}
}

// macZip reports whether a zip package is the macOS archive an application
// bundle updates from rather than the Windows per-user one: named by an osx
// rid, or with no rid on a Mac.
func macZip(rid string) bool {
	return strings.HasPrefix(rid, "osx-") || rid == "" && goosNow == "darwin"
}

// Package builds the program and writes a package.
func Package(ctx context.Context, o PackageOptions) (*PackageResult, error) {
	if !o.Manifest.Write {
		return buildPackage(ctx, o)
	}
	p, err := Load(o.Dir)
	if err != nil {
		return nil, err
	}
	key, err := manifestSigner(p, o.Format, o.Manifest)
	if err != nil {
		return nil, err
	}
	res, err := buildPackage(ctx, o)
	if err != nil {
		return nil, err
	}
	rid, target := o.RID, o.Format
	if o.Format == "zip" {
		if macZip(o.RID) {
			// The macOS archive is for Apple silicon; its target names the
			// installation it replaces.
			res.Manifest, err = writeManifest(p, o.Manifest, key, "macos-app", "arm64", res.File)
			if err != nil {
				return nil, err
			}
			return res, nil
		}
		target = "windows-folder"
	}
	if o.Format == "msix" || o.Format == "zip" {
		rid = strings.Replace(rid, "win-", "linux-", 1)
	}
	arch, err := goArch(rid)
	if err != nil {
		return nil, err
	}
	res.Manifest, err = writeManifest(p, o.Manifest, key, target, arch, res.File)
	if err != nil {
		return nil, err
	}
	return res, nil
}

func buildPackage(ctx context.Context, o PackageOptions) (*PackageResult, error) {
	switch o.Format {
	case "deb", "appimage", "web", "msix", "app", "dmg", "zip":
	case "":
		return nil, &Error{Code: "format_required", Message: "name a format with --format deb, appimage, web, msix, app, dmg or zip", Usage: true}
	default:
		return nil, &Error{Code: "unknown_format", Message: "format " + o.Format + " is not available; use deb, appimage, web, msix, app, dmg or zip", Usage: true}
	}
	p, err := Load(o.Dir)
	if err != nil {
		return nil, err
	}
	if o.Format == "app" || o.Format == "dmg" || o.Format == "zip" && macZip(o.RID) {
		return packageMac(ctx, o, p)
	}
	if o.Format == "zip" {
		return packageZip(ctx, p, o)
	}
	if o.Format == "msix" {
		return packageMSIX(ctx, o, p)
	}
	if o.Format == "web" {
		out := o.Output
		if out == "" {
			out = "."
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return nil, err
		}
		res := &PackageResult{Format: "web", Package: p.Name, Version: p.Version}
		if err := packageWeb(ctx, p, out, res); err != nil {
			return nil, err
		}
		return res, nil
	}
	arch, err := goArch(o.RID)
	if err != nil {
		return nil, err
	}
	icon, err := p.LoadIcon()
	if err != nil {
		return nil, err
	}
	if o.Format == "deb" && p.Maintainer == "" {
		return nil, projectErr("maintainer_required", "a deb needs a maintainer; set \"maintainer\" in %s to \"Name <address>\"", File)
	}
	if o.Format == "appimage" && icon == nil {
		return nil, projectErr("icon_required", "an AppImage needs an icon; set \"icon\" in %s to a PNG or SVG file", File)
	}
	out := o.Output
	if out == "" {
		out = "."
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "oneapp-package-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	exe, err := BuildProgram(ctx, p, work, arch, o.Debug)
	if err != nil {
		return nil, err
	}
	res := &PackageResult{Format: o.Format, Package: p.PackageName, Version: p.Version}
	var file string
	var data []byte
	switch o.Format {
	case "deb":
		file = fmt.Sprintf("%s_%s_%s.deb", p.PackageName, p.Version, arch)
		deps, err := DebDepends(exe, p.DebDepends)
		if err != nil {
			return nil, err
		}
		res.Depends = deps
		var buf bytes.Buffer
		if err := writeDeb(&buf, p, icon, exe, arch, deps); err != nil {
			return nil, err
		}
		data = buf.Bytes()
	case "appimage":
		file = AppImageFileName(p, arch)
		res.Package = p.Name
		data, err = BuildAppImage(ctx, AppImageSpec{Project: p, Icon: icon, Exe: exe, Arch: arch})
		if err != nil {
			return nil, err
		}
	}
	res.File = filepath.Join(out, file)
	if abs, err := filepath.Abs(res.File); err == nil {
		res.File = abs
	}
	mode := os.FileMode(0o644)
	if o.Format == "appimage" {
		mode = 0o755
	}
	if err := os.WriteFile(res.File, data, mode); err != nil {
		return nil, err
	}
	res.Size = int64(len(data))
	return res, nil
}

// BuildProgram compiles the project's program into dir and returns its path.
func BuildProgram(ctx context.Context, p *Project, dir, goarch string, debug bool) (string, error) {
	exe := filepath.Join(dir, p.PackageName)
	o := BuildOptions{Dir: p.Dir, Package: p.Main, Output: exe, GOOS: "linux", GOARCH: goarch, Release: !debug, Ldflags: p.stamp()}
	if debug {
		o.Tags = []string{"oneapp_debug"}
	}
	if err := Build(ctx, o); err != nil {
		return "", err
	}
	return exe, nil
}

func writeDeb(w *bytes.Buffer, p *Project, icon *IconInfo, exe, arch string, deps []string) error {
	prog, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	t := Epoch()
	mimes, _ := p.mimeTypes()
	entry := Entry{Name: p.Name, Comment: p.Comment, Categories: p.Categories, Exec: "/usr/bin/" + p.PackageName, Icon: "", WMClass: p.ID, MimeTypes: mimes}
	bundled, err := p.BundledFiles(p.PackageName)
	if err != nil {
		return err
	}
	files := []DebFile{
		{Path: "usr/lib/" + p.PackageName + "/" + p.PackageName, Data: prog, Mode: 0o755},
		{Path: "usr/bin/" + p.PackageName, Link: "../lib/" + p.PackageName + "/" + p.PackageName},
	}
	// Bundled files sit beside the program, where oneapp.ResourceDir finds them.
	for _, f := range bundled {
		files = append(files, DebFile{Path: "usr/lib/" + p.PackageName + "/" + f.Path, Data: f.Data, Mode: f.Mode})
	}
	if icon != nil {
		b, err := os.ReadFile(icon.Path)
		if err != nil {
			return err
		}
		entry.Icon = p.ID
		files = append(files, DebFile{Path: "usr/share/icons/hicolor/" + iconDir(icon) + "/" + p.ID + iconExt(icon), Data: b})
	}
	// dpkg's triggers rebuild the MIME and desktop databases.
	if x := p.mimePackage(); x != nil {
		files = append(files, DebFile{Path: "usr/share/mime/packages/" + p.ID + ".xml", Data: x})
	}
	files = append(files, DebFile{Path: "usr/share/applications/" + p.ID + ".desktop", Data: []byte(entry.Text())})
	copyright := "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/\nUpstream-Name: " + p.Name + "\n"
	if p.Homepage != "" {
		copyright += "Source: " + p.Homepage + "\n"
	}
	copyright += "\nFiles: *\nCopyright: " + fmt.Sprint(t.Year()) + " " + p.Maintainer + "\nLicense: " + p.License + "\n"
	files = append(files, DebFile{Path: "usr/share/doc/" + p.PackageName + "/copyright", Data: []byte(copyright)})
	changelogName := "changelog.gz"
	if i := strings.LastIndex(p.Version, "-"); i >= 0 {
		changelogName = "changelog.Debian.gz"
	}
	changelog := fmt.Sprintf("%s (%s) unstable; urgency=low\n\n  * Release %s.\n\n -- %s  %s\n", p.PackageName, p.Version, p.Version, p.Maintainer, t.Format(time.RFC1123Z))
	var cz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&cz, gzip.BestCompression)
	zw.Write([]byte(changelog))
	zw.Close()
	files = append(files, DebFile{Path: "usr/share/doc/" + p.PackageName + "/" + changelogName, Data: cz.Bytes()})
	desc := p.Comment
	if p.Description != "" {
		desc += "\n" + p.Description
	}
	return BuildDeb(w, DebSpec{Package: p.PackageName, Version: p.Version, Arch: arch, Maintainer: p.Maintainer, Section: p.DebSection,
		Homepage: p.Homepage, Description: desc, Depends: deps, Recommends: DebRecommends, Files: files, Time: t})
}
