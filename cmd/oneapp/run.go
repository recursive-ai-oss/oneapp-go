package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"recursiveai.org/go/oneapp/internal/harness"
	"recursiveai.org/go/oneapp/internal/pack"
)

// cmdRun builds the project with the harness and hot reload on, starts it
// and prints where it listens.
func cmdRun(e *env, args []string) error {
	p, err := flags([]string{"headless", "detach", "tcp"}, []string{"timeout"}).parse(args[1:])
	if err != nil {
		return err
	}
	dir := "."
	switch len(p.pos) {
	case 0:
	case 1:
		dir = p.pos[0]
	default:
		return usagef("usage: oneapp run <dir> [--headless] [--detach] [--tcp] [--timeout SECONDS] [-- app arguments]")
	}
	secs, ok, err := p.int("timeout")
	if err != nil {
		return err
	}
	if !ok {
		secs = 300
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return &pack.Error{Code: "project_not_found", Message: dir + " is not a folder; give the project folder", Usage: true}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(secs)*time.Second)
	defer cancel()

	runDir, err := runFolder(dir)
	if err != nil {
		return err
	}
	exe := filepath.Join(runDir, pack.ExeName("app"))
	extra, err := pack.DebugBuild(ctx, dir, exe)
	if err != nil {
		if ctx.Err() != nil {
			return &noAppError{fmt.Sprintf("the build did not finish within %d seconds (--timeout)", secs)}
		}
		return err
	}
	folder, err := harness.PrivateFolder()
	if err != nil {
		return err
	}
	info := filepath.Join(folder, fmt.Sprintf("run-%d.json", time.Now().UnixNano()))
	listen := "unix:auto"
	if p.set["tcp"] {
		listen = "tcp:0"
	}
	cmd := exec.Command(exe, p.after...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), extra...), "ONEAPP_HARNESS="+listen, "ONEAPP_HARNESS_INFO="+info)
	if p.set["headless"] {
		cmd.Env = append(cmd.Env, "ONEAPP_BACKEND=headless")
	}
	logPath := filepath.Join(runDir, "log")
	if p.set["detach"] {
		lf, err := os.Create(logPath)
		if err != nil {
			return err
		}
		defer lf.Close()
		cmd.Stdout, cmd.Stderr = lf, lf
		cmd.SysProcAttr = childAttr(true)
	} else {
		cmd.Stdout, cmd.Stderr = e.stderr, e.stderr
		cmd.SysProcAttr = childAttr(false)
	}
	if err := cmd.Start(); err != nil {
		return &failError{"start_failed", "starting the app: " + err.Error()}
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	stop := func() {
		signalGroup(cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
			killGroup(cmd.Process.Pid)
			<-exited
		}
	}

	var t target
	for {
		if tt, err := readInfo(info); err == nil {
			if c, err := dial(tt, time.Second); err == nil {
				c.close()
				t = tt
				break
			}
		}
		select {
		case err := <-exited:
			tail := ""
			if b, rerr := os.ReadFile(logPath); rerr == nil {
				tail = ": " + tailOf(string(b), 1500)
			}
			_ = err
			return &failError{"app_exited", "the app exited before it listened" + tail}
		case <-ctx.Done():
			stop()
			return &noAppError{fmt.Sprintf("the app did not listen within %d seconds (--timeout)", secs)}
		case <-time.After(50 * time.Millisecond):
		}
	}
	out := map[string]any{"pid": cmd.Process.Pid, "launcherPid": os.Getpid(), "address": t.Address, "info": info}
	if p.set["detach"] {
		out["log"] = logPath
		return printJSON(e.stdout, out)
	}
	if err := printJSON(e.stdout, out); err != nil {
		return err
	}
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	for {
		select {
		case s := <-sig:
			signalGroup(cmd.Process.Pid, s)
		case err := <-exited:
			if err != nil {
				return &failError{"app_failed", "the app ended with an error: " + err.Error()}
			}
			return nil
		}
	}
}

func tailOf(s string, n int) string {
	if len(s) > n {
		return "..." + s[len(s)-n:]
	}
	return s
}

// runFolder makes a fresh folder for one run's build under the user's cache.
// Each run gets its own, because a running program's file cannot be rewritten.
func runFolder(project string) (string, error) {
	cache := os.Getenv("XDG_CACHE_HOME")
	if cache == "" {
		home, _ := os.UserHomeDir()
		cache = filepath.Join(home, ".cache")
	}
	sum := sha256.Sum256([]byte(project))
	base := filepath.Join(cache, "oneapp", "run", hex.EncodeToString(sum[:6]))
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	// Folders of earlier runs are removed once a day old; the program in one
	// that is still running keeps working after its file is unlinked.
	if es, err := os.ReadDir(base); err == nil {
		for _, en := range es {
			if fi, err := en.Info(); err == nil && time.Since(fi.ModTime()) > 24*time.Hour {
				os.RemoveAll(filepath.Join(base, en.Name()))
			}
		}
	}
	return os.MkdirTemp(base, "r-")
}
