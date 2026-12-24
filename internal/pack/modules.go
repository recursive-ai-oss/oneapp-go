package pack

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
)

// ResolveModules fills in a new project's go.sum and indirect requirements, as
// its first build needs. A project inside a Go workspace resolves its modules
// through the workspace and is left as it is.
func ResolveModules(ctx context.Context, dir string) error {
	goBin, err := GoCommand()
	if err != nil {
		return err
	}
	run := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, goBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		if err := cmd.Run(); err != nil {
			return "", &Error{Code: "modules_failed", Message: "go " + strings.Join(args, " ") + " failed: " + clip(errOut.String(), 4000)}
		}
		return strings.TrimSpace(out.String()), nil
	}
	if work, err := run("env", "GOWORK"); err != nil || (work != "" && work != "off") {
		return err
	}
	_, err = run("mod", "tidy")
	return err
}
