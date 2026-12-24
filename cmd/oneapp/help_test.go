package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpPerCommand(t *testing.T) {
	for _, c := range commands {
		if usages[c.name] == "" {
			t.Errorf("%s has no usage", c.name)
		}
	}
	for _, args := range [][]string{{"new", "-h"}, {"run", "--help"}, {"help", "serve"}, {"serve", "-h"}, {"click", "--help"}} {
		if code, out := run(t, args...); code != 0 || !strings.Contains(out, "usage: oneapp ") {
			t.Errorf("%v: exit %d: %s", args, code, out)
		}
	}
}

func TestMistakeInATerminalIsText(t *testing.T) {
	var out, errOut bytes.Buffer
	code := execute(&env{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, terminal: true}, []string{"new", "--nope"})
	if code != exitUsage || out.Len() != 0 || !strings.HasPrefix(errOut.String(), "oneapp new: ") {
		t.Fatalf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestFailedNewLeavesNothing(t *testing.T) {
	t.Setenv("ONEAPP_GO_TOOL", filepath.Join(t.TempDir(), "no-go"))
	missing, empty := filepath.Join(t.TempDir(), "demo"), t.TempDir()
	for _, dir := range []string{missing, empty} {
		if code, out := run(t, "new", dir, "--name", "demo"); code == 0 {
			t.Fatal(out)
		}
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("the folder new made is still there")
	}
	if es, _ := os.ReadDir(empty); len(es) != 0 {
		t.Errorf("%d files left", len(es))
	}
}
