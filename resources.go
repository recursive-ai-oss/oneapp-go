package oneapp

import (
	"errors"
	"os"
	"path/filepath"
)

// ResourceDirEnv names an environment variable that overrides ResourceDir, for
// running an app from its source tree, where the files listed under "files"
// in oneapp.json live in a folder of the project instead of beside the program.
const ResourceDirEnv = "ONEAPP_RESOURCE_DIR"

// ErrNoResourceDir is returned by ResourceDir when the program's own location
// is unknown, as in a browser, where bundled files are fetched from the
// site by URL instead.
var ErrNoResourceDir = errors.New("oneapp: the program's folder is unknown on this platform")

// ResourceDir returns the folder that holds the files `oneapp package` and
// `oneapp install` carry for the app (the "files" list in oneapp.json): the
// folder of the running program, with symbolic links resolved. That is
// /usr/lib/<package> for a deb (the program is started through a link in
// /usr/bin), usr/bin inside an AppImage's mounted image ($APPDIR/usr/bin),
// and the install folder after `oneapp install`. If ResourceDirEnv is set it
// wins, so a program started with `go run` can point at its project's files.
//
// The folder may be read-only; write app data elsewhere.
func ResourceDir() (string, error) {
	if d := os.Getenv(ResourceDirEnv); d != "" {
		return d, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", errors.Join(ErrNoResourceDir, err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe), nil
}

// ResourcePath returns the full path of a bundled file, given its destination
// relative to ResourceDir, in slash-separated form ("recorder",
// "models/small.bin").
func ResourcePath(name string) (string, error) {
	d, err := ResourceDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, filepath.FromSlash(name)), nil
}
