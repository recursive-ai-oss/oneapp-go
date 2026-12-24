package update

import (
	"fmt"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"runtime"
	"strings"
)

// installation is how the running program is installed.
// plainFolder is a program someone unpacked or copied where it runs: whoever
// did that updates it.
func plainFolder() installation {
	return installation{kind: "folder", managedBy: "whoever installed it"}
}

type installation struct {
	kind      string
	managedBy string
	path      string // the file or bundle Apply replaces; empty when it cannot
}

func detect() installation {
	exe, err := os.Executable()
	if err != nil {
		return plainFolder()
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return detectFrom(runtime.GOOS, exe, os.Getenv("APPIMAGE"), os.Getenv("APPDIR"))
}

func detectFrom(goos, exe, appImage, appDir string) installation {
	switch goos {
	case "windows":
		if packageFamily(exe) != "" {
			return installation{kind: "msix", path: exe}
		}
		// The per-user installer leaves its uninstall script beside the program.
		if st, err := os.Stat(filepath.Join(filepath.Dir(exe), "uninstall.ps1")); err == nil && st.Mode().IsRegular() {
			return installation{kind: "windows-folder", path: exe}
		}
		return plainFolder()
	case "darwin":
		if b := bundleOf(exe); b != "" {
			return installation{kind: "macos-app", path: b}
		}
		return plainFolder()
	case "linux":
	default:
		return plainFolder()
	}
	// APPIMAGE is inherited by every child of an AppImage, so it counts only
	// when this program runs from inside that image's folder; otherwise a
	// program started by another AppImage would overwrite it.
	if appImage != "" && appDir != "" && filepath.IsAbs(appImage) && within(appDir, exe) {
		if real, err := filepath.EvalSymlinks(appImage); err == nil {
			if st, err := os.Stat(real); err == nil && st.Mode().IsRegular() {
				return installation{kind: "appimage", path: real}
			}
		}
	}
	if strings.HasPrefix(exe, "/usr/") && !strings.HasPrefix(exe, "/usr/local/") {
		return installation{kind: "deb", managedBy: "the system's package manager"}
	}
	return plainFolder()
}

func within(dir, path string) bool {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// apply puts the checked download in place of this installation and returns
// the program to start afterwards, "" when the system starts it.
func (i installation) apply(appID, version, from string, f *manifest.File) (start string, err error) {
	switch i.kind {
	case "appimage":
		return i.path, replace(i.path, from, f)
	case "macos-app":
		return bundleProgram(i.path), replaceBundle(i.path, from, f)
	case "windows-folder":
		return i.path, installFolder(i.path, appID, version, from, f)
	case "msix":
		return "", installPackage(i.path, from, f)
	}
	return "", ErrUnsupported
}

// privateCopy writes the download to a new file of the user's own and checks
// it there, so what was checked is what is unpacked or installed.
func privateCopy(to, from string, f *manifest.File) error {
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = copyVerified(out, from, f)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// replace writes the checked download beside target and renames it over
// target.
func replace(target, from string, f *manifest.File) (err error) {
	old, err := os.Stat(target)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".update-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	defer func() {
		tmp.Close()
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	if err := copyVerified(tmp, from, f); err != nil {
		return fmt.Errorf("%w: %w", ErrInstall, err)
	}
	// The old file's permissions, and the owner can run it.
	if err := tmp.Chmod(old.Mode().Perm() | 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return fmt.Errorf("%w: %v", ErrInstall, err)
	}
	if d, err := os.Open(filepath.Dir(target)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}
