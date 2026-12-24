package main

import "syscall"

// childAttr gives a detached child its own process group, so an interrupt of
// the console this command ran in does not reach it (CreateProcess,
// CREATE_NEW_PROCESS_GROUP).
func childAttr(detach bool) *syscall.SysProcAttr {
	if detach {
		return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	}
	return nil
}
