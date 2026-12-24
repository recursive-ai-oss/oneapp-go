//go:build !unix

package main

import "os"

// signalGroup ends the process: Windows has no group signals, so every signal
// stops it.
func signalGroup(pid int, _ os.Signal) { killGroup(pid) }

func killGroup(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// alive cannot ask without opening the process; the connection decides.
func alive(int) bool { return true }
