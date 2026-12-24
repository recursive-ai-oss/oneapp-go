//go:build !unix && !windows

package main

import "syscall"

// childAttr: there are no sessions or process groups to set up here.
func childAttr(bool) *syscall.SysProcAttr { return nil }
