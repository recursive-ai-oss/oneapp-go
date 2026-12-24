package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// afterEnv names the process a restarted program waits for: the one that
// installed it and is ending.
const afterEnv = "ONEAPP_UPDATE_AFTER"

// The new program holds here, before main, until the old one has ended, then
// removes the files the update replaced, which were in use until now.
func init() {
	v, ok := os.LookupEnv(afterEnv)
	if !ok {
		return
	}
	os.Unsetenv(afterEnv)
	waitForProcess(v, time.Minute)
	if exe, err := os.Executable(); err == nil {
		_ = os.RemoveAll(filepath.Join(filepath.Dir(exe), oldFolder))
	}
}

// waitForProcess returns once the process named by pid has ended, or after
// limit. A process that cannot be opened has already ended.
func waitForProcess(pid string, limit time.Duration) {
	n, err := strconv.ParseUint(pid, 10, 32)
	if err != nil || n == 0 {
		return
	}
	// SYNCHRONIZE (winnt.h) is enough to wait on a process handle.
	h, err := syscall.OpenProcess(0x00100000, false, uint32(n))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	_, _ = syscall.WaitForSingleObject(h, uint32(limit/time.Millisecond))
}

// restartAfterExit starts the installed program with this one's arguments, in a
// process group of its own so it outlives this one's console.
func restartAfterExit(path string) error {
	cmd := exec.Command(path, os.Args[1:]...)
	cmd.Env = append(os.Environ(), afterEnv+"="+strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	return cmd.Start()
}
