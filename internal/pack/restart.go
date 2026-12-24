package pack

import (
	"context"
	"os"
	"os/exec"
	"strconv"
)

// Rebuild compiles the program in dir again for development into out: it runs
// `go generate` first, since a change to a template that needs new code (or to
// a Go file the templates use) changes the generated code too.
func Rebuild(ctx context.Context, dir, out string) error {
	if err := Generate(ctx, dir); err != nil {
		return err
	}
	return Build(ctx, BuildOptions{Dir: dir, Output: out, Tags: DebugTags})
}

// Respawn starts exe as a new process of the same program: the same
// arguments and the environment plus env. It stays in the caller's process
// group, so stopping the group (a terminal's interrupt, a supervisor) stops the
// rebuilt program too, and it outlives the caller itself. The new process
// waits for waitPID (the caller) to end before it opens its window; see
// ONEAPP_RELOAD_WAIT_PID in the app host.
func Respawn(exe string, args []string, env []string, waitPID int) (int, error) {
	cmd := exec.Command(exe, args...)
	cmd.Env = append(append(os.Environ(), env...), "ONEAPP_RELOAD_WAIT_PID="+strconv.Itoa(waitPID))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}
	if err := cmd.Start(); err != nil {
		return 0, &Error{Code: "restart_failed", Message: "starting the rebuilt program: " + err.Error()}
	}
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}
