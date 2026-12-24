//go:build oneapp_debug && unix

package oneapp

import (
	"syscall"
	"time"
)

// waitForExit polls until no process has the id (kill(2) with signal 0 only
// checks that it exists) or the limit passes.
func waitForExit(pid int, limit time.Duration) {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
	}
}
