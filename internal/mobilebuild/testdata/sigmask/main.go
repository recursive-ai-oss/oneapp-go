// Command sigmask prints, for each of a few threads of the runtime, which of
// signals 32, 33 and 34 are blocked on it.
package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

func main() {
	const threads = 4
	masks := make(chan uint64)
	release := make(chan struct{})
	for range threads {
		go func() {
			runtime.LockOSThread() // a thread of its own until release
			var mask uint64
			syscall.RawSyscall6(syscall.SYS_RT_SIGPROCMASK, 0, 0, uintptr(unsafe.Pointer(&mask)), 8, 0, 0)
			masks <- mask
			<-release
		}()
	}
	for range threads {
		fmt.Println((<-masks >> 31) & 7)
	}
	close(release)
}
