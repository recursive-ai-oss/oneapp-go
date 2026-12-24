package mobilebuild

import (
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

// testedGo lists the Go releases, by minor version, that the mobile builds have
// been checked with. The builds depend on details of the Go runtime, so this is
// the one list to extend after checkgo.sh passes with a new release.
var testedGo = []string{"1.24", "1.25", "1.26"}

// checkingNewGo lets a build go ahead with a release that is not on the list.
// It is true only under the oneapp_checkgo build tag, which checkgo.sh sets to
// try a new release; nothing at run time can set it.
var checkingNewGo = false

// checkGoVersion accepts a tested release as go env GOVERSION names it, such as
// "go1.26.8" or "go1.25.1 X:experiment". Release candidates and development
// builds are not releases.
func checkGoVersion(version string) error {
	name, _, _ := strings.Cut(version, " ")
	if number, ok := strings.CutPrefix(name, "go"); ok {
		parts := strings.Split(number, ".")
		if len(parts) >= 2 && len(parts) <= 3 && slices.Contains(testedGo, parts[0]+"."+parts[1]) &&
			(len(parts) == 2 || isNumber(parts[2])) {
			return nil
		}
	}
	return fmt.Errorf("the Android and iOS builds depend on details of the Go runtime and are tested with Go %s.x only, not %q; use one of those releases (the GOTOOLCHAIN variable selects one)",
		strings.Join(testedGo, ".x, "), version)
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// goEnv asks the go command that will build the program in dir for a setting.
func goEnv(ctx context.Context, dir, key string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", key)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go env %s: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}
