//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

// childAttr puts the child in a session of its own when it must outlive the
// command (detach), otherwise in a process group of its own so a signal can
// reach it and everything it started.
func childAttr(detach bool) *syscall.SysProcAttr {
	if detach {
		return &syscall.SysProcAttr{Setsid: true}
	}
	return &syscall.SysProcAttr{Setpgid: true}
}

// signalGroup sends sig to the child's process group.
func signalGroup(pid int, sig os.Signal) {
	if s, ok := sig.(syscall.Signal); ok {
		_ = syscall.Kill(-pid, s)
	}
}

// killGroup ends the child's process group.
func killGroup(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) }

// alive reports whether a process with this id exists (one owned by another
// user counts: kill(2) answers EPERM for it).
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
