package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// DataDir returns the folder for files the app keeps that are not settings:
// under XDG_DATA_HOME (or ~/.local/share) on Linux, %LocalAppData% on Windows
// and Application Support on macOS. id is treated as by [Dir]. The folder is
// not created.
func DataDir(id string) (string, error) {
	dir, err := Dir(id)
	if err != nil {
		return "", err
	}
	var base string
	switch runtime.GOOS {
	case "windows":
		if base = os.Getenv("LocalAppData"); base == "" {
			return "", fmt.Errorf("settings: %%LocalAppData%% is not set")
		}
	case "darwin", "ios":
		return dir, nil
	default:
		// The base directory specification ignores a relative value.
		if base = os.Getenv("XDG_DATA_HOME"); !filepath.IsAbs(base) {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", fmt.Errorf("settings: %w", err)
			}
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, filepath.Base(dir)), nil
}
