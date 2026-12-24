//go:build oneapp_debug && !unix && !windows

package oneapp

import "time"

// waitForExit: this system has no way to wait for another process's end, and
// no desktop host runs here.
func waitForExit(int, time.Duration) {}
