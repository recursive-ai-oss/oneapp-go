//go:build unix

package update

import (
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestRestartCommand(t *testing.T) {
	args := []string{"a b", "$(reboot)", "--x='"}
	cmd := restartCommand("/opt/My App.AppImage", args, []string{"HOME=/h", "APPIMAGE=/old", "APPDIR=/d", "ARGV0=x", "OWD=/", "APPDIRS=1", afterEnv + "=7"}, 42)
	if cmd.Path != "/opt/My App.AppImage" || !slices.Equal(cmd.Args[1:], args) {
		t.Fatalf("%q %q", cmd.Path, cmd.Args)
	}
	if !slices.Equal(cmd.Env, []string{"HOME=/h", "APPDIRS=1", afterEnv + "=42"}) {
		t.Fatal(cmd.Env)
	}
}

// Only the real parent is waited for, and never past the limit.
func TestWaitForParent(t *testing.T) {
	start := time.Now()
	for _, v := range []string{"", "x", "1", strconv.Itoa(os.Getpid())} {
		waitForParent(v, time.Minute)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("waited for a process that is not the parent")
	}
	start = time.Now()
	waitForParent(strconv.Itoa(os.Getppid()), 200*time.Millisecond)
	if d := time.Since(start); os.Getppid() > 1 && d < 200*time.Millisecond {
		t.Fatalf("returned after %v while the parent runs", d)
	}
}
