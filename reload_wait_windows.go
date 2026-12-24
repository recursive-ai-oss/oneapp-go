//go:build oneapp_debug && windows

package oneapp

import (
	"syscall"
	"time"
)

// processSynchronize is the SYNCHRONIZE access right (winnt.h): enough to wait
// on a process handle.
const processSynchronize = 0x00100000

// waitForExit waits on the process handle until the process ends or the limit
// passes. A process that cannot be opened is already gone (or not ours to wait
// for), so there is nothing to wait for.
func waitForExit(pid int, limit time.Duration) {
	h, err := syscall.OpenProcess(processSynchronize, false, uint32(pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	// WaitForSingleObject takes milliseconds; the result is WAIT_OBJECT_0 when
	// the process ended and WAIT_TIMEOUT when the limit passed: both end the wait.
	_, _ = syscall.WaitForSingleObject(h, uint32(limit/time.Millisecond))
}
