package harness

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// PrivateFolder returns the folder for sockets and discovery files, creating
// it 0700. The user's temp folder is used when the longest path in it fits a
// socket address, /tmp otherwise; an existing folder others can read is refused.
func PrivateFolder() (string, error) {
	name := "oneapp-harness-" + userName()
	dir := filepath.Join(os.TempDir(), name)
	if len(dir)+1+len("4294967295.sock") > MaxSocketPath {
		dir = filepath.Join("/tmp", name)
	}
	if st, err := os.Stat(dir); err == nil {
		if !st.IsDir() {
			return "", fmt.Errorf("harness: %s is not a folder", dir)
		}
		if openToOthers(st) {
			return "", fmt.Errorf("harness: %s is readable by others; remove it so the harness can make a private one", dir)
		}
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("harness: %w", err)
	}
	_ = os.Chmod(dir, 0o700)
	return dir, nil
}

// userName is the account name without a Windows domain ("HOST\name"), whose
// separator would otherwise make the folder name a path.
func userName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username[strings.LastIndexByte(u.Username, '\\')+1:]
	}
	if v := os.Getenv("USER"); v != "" {
		return v
	}
	return strconv.Itoa(os.Getuid())
}

// Folders lists the folders a tool looks in for discovery files: the private
// folder under the user's temp folder and the one under /tmp, which an app
// uses when the first path is too long for a socket. Folders that do not
// exist are listed too; the caller skips them. Any other oneapp-harness-*
// folder in those two places that the calling user owns is listed as well:
// a tool that sees the same files under another account name (a user
// namespace maps the owner to "root") still finds the app.
func Folders() []string {
	name := "oneapp-harness-" + userName()
	a := filepath.Join(os.TempDir(), name)
	b := filepath.Join("/tmp", name)
	out := []string{a}
	if a != b {
		out = append(out, b)
	}
	for _, base := range []string{os.TempDir(), "/tmp"} {
		matches, _ := filepath.Glob(filepath.Join(base, "oneapp-harness-*"))
		for _, m := range matches {
			if slices.Contains(out, m) {
				continue
			}
			if st, err := os.Stat(m); err == nil && st.IsDir() && ownedByMe(st) {
				out = append(out, m)
			}
		}
	}
	return out
}
