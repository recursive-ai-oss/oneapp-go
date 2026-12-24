//go:build unix

package update

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// afterEnv names the process a restarted program waits for: the one that
// installed it and is ending.
const afterEnv = "ONEAPP_UPDATE_AFTER"

// The new program holds here, before main, until the old one has ended, so the
// two never both claim the app's single-instance name or files.
func init() {
	if v, ok := os.LookupEnv(afterEnv); ok {
		os.Unsetenv(afterEnv)
		waitForParent(v, time.Minute)
	}
}

// waitForParent returns once the parent process named by pid has ended (this
// process then has another parent), or after limit. A pid that is not the
// parent's, such as an inherited setting, is not waited for.
func waitForParent(pid string, limit time.Duration) {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 1 {
		return
	}
	for end := time.Now().Add(limit); os.Getppid() == n && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
}

// restartAfterExit starts the installed program with this one's arguments. No
// shell is involved: the path and each argument reach it as they are.
func restartAfterExit(path string) error {
	return restartCommand(path, os.Args[1:], os.Environ(), os.Getpid()).Start()
}

func restartCommand(path string, args, env []string, pid int) *exec.Cmd {
	cmd := exec.Command(path, args...)
	cmd.Env = append(restartEnv(env), afterEnv+"="+strconv.Itoa(pid))
	// A session of its own, so it outlives this one's process group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}

// restartEnv drops what the old image's runtime set: the new one sets its own,
// and an inherited value would be read first.
func restartEnv(env []string) []string {
	var out []string
	for _, kv := range env {
		switch k, _, _ := strings.Cut(kv, "="); k {
		case "APPIMAGE", "APPDIR", "ARGV0", "OWD", afterEnv:
		default:
			out = append(out, kv)
		}
	}
	return out
}
