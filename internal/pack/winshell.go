package pack

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// powerShell runs a script with Windows PowerShell and returns what it wrote
// to standard output and standard error and its exit status. The script travels
// as -EncodedCommand (UTF-16LE in base64), so no quoting of it can go wrong.
func powerShell(ctx context.Context, script string) (stdout, stderr string, code int, err error) {
	exe := "powershell.exe"
	if root := os.Getenv("SystemRoot"); root != "" {
		if p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"); fileExistsPlain(p) {
			exe = p
		}
	}
	u := utf16.Encode([]rune(script))
	raw := make([]byte, 0, 2*len(u))
	for _, c := range u {
		raw = append(raw, byte(c), byte(c>>8))
	}
	cmd := exec.CommandContext(ctx, exe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(raw))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			return out.String(), errb.String(), ee.ExitCode(), nil
		}
		return "", "", -1, runErr
	}
	return out.String(), errb.String(), 0, nil
}

func fileExistsPlain(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// psQuote is a PowerShell single-quoted string.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// runTool runs a program and returns its combined output.
func runTool(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}
