package pack

import (
	"bufio"
	"bytes"
	"context"
	"image"
	_ "image/png" // icons are PNG files
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// DataHome is the user's data folder: XDG_DATA_HOME, else ~/.local/share.
func DataHome() string {
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

// InstallOptions says what to install.
type InstallOptions struct {
	// Dir is a project folder, or a path to an .AppImage file.
	Dir string
	// Prefix is where the program goes; default <data home>/oneapp for a
	// project (in a folder named after the id) and ~/Applications for an AppImage.
	Prefix string
	// Debug builds with the development harness.
	Debug bool
	// Unpackaged installs the files of a program on Windows even when a
	// certificate is configured; Signing holds the signing settings of the flags.
	Unpackaged bool
	Signing    SigningFlags
	// Mac holds the settings of a macOS bundle.
	Mac MacOptions
}

// InstallResult is what Install did.
type InstallResult struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Program string `json:"program"`
	Entry   string `json:"entry"`
	Icon    string `json:"icon,omitempty"`
	// Format, Package, Publisher and Signed describe a Windows install:
	// "msix" or "unpackaged".
	Format    string `json:"format,omitempty"`
	Package   string `json:"package,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Signed    string `json:"signed,omitempty"`
	// AppID, Bundle, Exec and DMG describe a macOS install, which always
	// names DMG: "" when no disk image was written.
	AppID  string  `json:"appId,omitempty"`
	Bundle string  `json:"bundle,omitempty"`
	Exec   string  `json:"exec,omitempty"`
	DMG    *string `json:"dmg,omitempty"`
	// PreviousVersion is the version an AppImage install replaced.
	PreviousVersion string `json:"previousVersion,omitempty"`
}

// Install builds a project, or takes an AppImage, and puts it in the user's
// launcher: the program under the prefix, a desktop entry in the applications
// folder and the icon in the hicolor theme (XDG Base Directory, Desktop Entry
// and Icon Theme specifications).
func Install(ctx context.Context, o InstallOptions) (*InstallResult, error) {
	if goosNow == "windows" {
		return installWindows(ctx, o)
	}
	if goosNow == "darwin" {
		return installMac(ctx, o)
	}
	if strings.HasSuffix(strings.ToLower(o.Dir), ".appimage") {
		return installAppImage(ctx, o)
	}
	p, err := Load(o.Dir)
	if err != nil {
		return nil, err
	}
	icon, err := p.LoadIcon()
	if err != nil {
		return nil, err
	}
	prefix := o.Prefix
	if prefix == "" {
		prefix = filepath.Join(DataHome(), "oneapp")
	}
	dir, err := filepath.Abs(filepath.Join(prefix, p.ID))
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "oneapp-install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	built, err := BuildProgram(ctx, p, work, hostArch(), o.Debug)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(built)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	exe := filepath.Join(dir, p.PackageName)
	if err := replaceFile(exe, b, 0o755); err != nil {
		return nil, err
	}
	bundled, err := p.BundledFiles(p.PackageName)
	if err != nil {
		return nil, err
	}
	for _, f := range bundled {
		to := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := replaceFile(to, f.Data, os.FileMode(f.Mode)); err != nil {
			return nil, err
		}
	}
	res := &InstallResult{ID: p.ID, Version: p.Version, Program: exe}
	mimes, defined := p.mimeTypes()
	entry := Entry{Name: p.Name, Comment: p.Comment, Categories: p.Categories, Exec: execQuote(exe), WMClass: p.ID, MimeTypes: mimes,
		Extra: [][2]string{{"X-OneApp-Install", dir}}}
	if icon != nil {
		ib, err := os.ReadFile(icon.Path)
		if err != nil {
			return nil, err
		}
		entry.Icon = p.ID
		res.Icon, err = writeIcon(p.ID, icon, ib)
		if err != nil {
			return nil, err
		}
	}
	res.Entry, err = writeEntry(p.ID, entry)
	if err != nil {
		return nil, err
	}
	if err := registerDocuments(ctx, p.ID, p.mimePackage(), mimes, defined); err != nil {
		return nil, err
	}
	return res, nil
}

func writeEntry(id string, e Entry) (string, error) {
	dir := filepath.Join(DataHome(), "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, id+".desktop")
	return path, replaceFile(path, []byte(e.Text()), 0o644)
}

func writeIcon(id string, icon *IconInfo, data []byte) (string, error) {
	dir := filepath.Join(DataHome(), "icons", "hicolor", filepath.FromSlash(iconDir(icon)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, id+iconExt(icon))
	return path, replaceFile(path, data, 0o644)
}

// replaceFile writes data beside path and renames it over, so a running copy
// keeps its old file.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readKeys reads the Key=Value lines of a desktop entry's main group.
func readKeys(text string) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(text))
	in := false
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") {
			in = l == "[Desktop Entry]"
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok && in {
			out[strings.TrimSpace(k)] = v
		}
	}
	return out
}

// extractFromImage unpacks entries of an AppImage matching pattern into a
// fresh folder by running the image's own --appimage-extract, which needs no
// FUSE, and returns the folder (the caller removes it).
func extractFromImage(ctx context.Context, image, pattern string) (string, error) {
	tmp, err := os.MkdirTemp("", "oneapp-appimage-")
	if err != nil {
		return "", err
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(cctx, image, "--appimage-extract", pattern)
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "APPIMAGE_EXTRACT_AND_RUN=1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		os.RemoveAll(tmp)
		return "", &Error{Code: "appimage_unreadable", Message: "the AppImage did not answer --appimage-extract: " + clip(out.String(), 400)}
	}
	return filepath.Join(tmp, "squashfs-root"), nil
}

// maxMimePackage bounds the MIME package taken from an image.
const maxMimePackage = 1 << 20

// imageMimePackage reads the app's MIME package out of an AppImage.
func imageMimePackage(ctx context.Context, image, id string) ([]byte, error) {
	root, err := extractFromImage(ctx, image, "usr/share/mime/packages/"+id+".xml")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(filepath.Dir(root))
	path := filepath.Join(root, "usr", "share", "mime", "packages", id+".xml")
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() || st.Size() > maxMimePackage {
		return nil, nil
	}
	return os.ReadFile(path)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func installAppImage(ctx context.Context, o InstallOptions) (*InstallResult, error) {
	src, err := filepath.Abs(o.Dir)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(src); err != nil || st.IsDir() {
		return nil, projectErr("appimage_not_found", "%s is not a file", o.Dir)
	}
	root, err := extractFromImage(ctx, src, "*.desktop")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(filepath.Dir(root))
	ents, _ := filepath.Glob(filepath.Join(root, "*.desktop"))
	if len(ents) != 1 {
		return nil, &Error{Code: "appimage_invalid", Message: "the AppImage must hold exactly one .desktop file at its top"}
	}
	text, err := os.ReadFile(ents[0])
	if err != nil {
		return nil, err
	}
	id := strings.TrimSuffix(filepath.Base(ents[0]), ".desktop")
	keys := readKeys(string(text))
	prefix := o.Prefix
	if prefix == "" {
		home, _ := os.UserHomeDir()
		prefix = filepath.Join(home, "Applications")
	}
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		return nil, err
	}
	dest, err := filepath.Abs(filepath.Join(prefix, filepath.Base(src)))
	if err != nil {
		return nil, err
	}
	res := &InstallResult{ID: id, Version: keys["X-AppImage-Version"], Program: dest}
	if old, err := os.ReadFile(filepath.Join(DataHome(), "applications", id+".desktop")); err == nil {
		res.PreviousVersion = readKeys(string(old))["X-AppImage-Version"]
	}
	if dest != src {
		b, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		if err := replaceFile(dest, b, 0o755); err != nil {
			return nil, err
		}
	}
	// The entry is the image's own, pointed at the installed file.
	e := Entry{Name: keys["Name"], Comment: keys["Comment"], Categories: keys["Categories"], Exec: execQuote(dest), Icon: keys["Icon"], WMClass: keys["StartupWMClass"],
		Extra: [][2]string{{"X-AppImage-Version", keys["X-AppImage-Version"]}, {"X-OneApp-AppImage", dest}}}
	if e.Name == "" {
		e.Name = id
	}
	if e.WMClass == "" {
		e.WMClass = id
	}
	for _, pat := range []string{"*.png", "*.svg"} {
		iroot, err := extractFromImage(ctx, dest, pat)
		if err != nil {
			continue
		}
		ms, _ := filepath.Glob(filepath.Join(iroot, pat))
		for _, m := range ms {
			if strings.HasPrefix(filepath.Base(m), ".") {
				continue
			}
			b, err := os.ReadFile(m)
			if err != nil {
				continue
			}
			ii := &IconInfo{Path: m, SVG: pat == "*.svg"}
			if !ii.SVG {
				cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
				if err != nil {
					continue
				}
				ii.Width, ii.Height = cfg.Width, cfg.Height
			}
			if res.Icon, err = writeIcon(id, ii, b); err != nil {
				os.RemoveAll(filepath.Dir(iroot))
				return nil, err
			}
			break
		}
		os.RemoveAll(filepath.Dir(iroot))
		if res.Icon != "" {
			break
		}
	}
	list := func(key string) []string {
		return slices.DeleteFunc(strings.Split(keys[key], ";"), func(t string) bool { return !mimePattern.MatchString(t) })
	}
	e.MimeTypes = list("MimeType")
	defined := list("X-OneApp-Defines")
	var xmlData []byte
	if len(defined) > 0 {
		e.Extra = append(e.Extra, [2]string{"X-OneApp-Defines", strings.Join(defined, ";") + ";"})
		if xmlData, err = imageMimePackage(ctx, dest, id); err != nil {
			return nil, err
		}
	}
	res.Entry, err = writeEntry(id, e)
	if err != nil {
		return nil, err
	}
	if err := registerDocuments(ctx, id, xmlData, e.MimeTypes, defined); err != nil {
		return nil, err
	}
	return res, nil
}

// UninstallResult is what Uninstall removed.
type UninstallResult struct {
	ID      string   `json:"id"`
	Removed []string `json:"removed"`
}

// Uninstall removes what Install added for an application id: the program
// (the file or folder the entry names), the entry and the icons. What the app
// saved in the user's own folders stays.
func Uninstall(id, prefix string) (*UninstallResult, error) {
	if goosNow == "darwin" {
		return uninstallMac(id, prefix)
	}
	if goosNow == "windows" {
		return uninstallWindows(context.Background(), id)
	}
	if !idPattern.MatchString(id) {
		return nil, &Error{Code: "invalid_id", Message: "give the application id, such as org.example.app", Usage: true}
	}
	entry := filepath.Join(DataHome(), "applications", id+".desktop")
	b, err := os.ReadFile(entry)
	if err != nil {
		return nil, &Error{Code: "not_installed", Message: id + " is not installed for this user (no " + entry + ")"}
	}
	keys := readKeys(string(b))
	res := &UninstallResult{ID: id}
	if f := keys["X-OneApp-AppImage"]; f != "" {
		if err := os.Remove(f); err == nil {
			res.Removed = append(res.Removed, f)
		}
	}
	if d := keys["X-OneApp-Install"]; d != "" && filepath.Base(d) == id && filepath.IsAbs(d) {
		if err := os.RemoveAll(d); err == nil {
			res.Removed = append(res.Removed, d)
		}
	}
	icons, _ := filepath.Glob(filepath.Join(DataHome(), "icons", "hicolor", "*", "apps", id+".*"))
	for _, i := range icons {
		if ext := filepath.Ext(i); ext == ".png" || ext == ".svg" {
			if os.Remove(i) == nil {
				res.Removed = append(res.Removed, i)
			}
		}
	}
	if err := os.Remove(entry); err != nil {
		return nil, err
	}
	res.Removed = append(res.Removed, entry)
	if x := mimePackagePath(id); fileExists(x) {
		res.Removed = append(res.Removed, x)
	}
	if err := registerDocuments(context.Background(), id, nil, nil, nil); err != nil {
		return nil, err
	}
	return res, nil
}
