//go:build unix

package harness

import (
	"os"
	"syscall"
)

// ownedByMe reports whether the folder belongs to the calling user.
func ownedByMe(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Geteuid()
}

// openToOthers reports whether other users have any access to the folder.
func openToOthers(st os.FileInfo) bool { return st.Mode().Perm()&0o077 != 0 }
