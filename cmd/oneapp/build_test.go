//go:build unix && !oneapp_checkgo

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The command people install refuses a Go release that has not been checked,
// whatever the environment says.
func TestBuildRefusesUncheckedGoRelease(t *testing.T) {
	bin, project := t.TempDir(), t.TempDir()
	// A go command of a release from the future.
	fake := "#!/bin/sh\n[ \"$1 $2\" = \"env GOVERSION\" ] && echo go1.99.0 && exit 0\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "oneapp.json"), []byte(`{"id": "org.example.app"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("ONEAPP_UNTESTED_GO", "1")
	for _, target := range []string{"android", "ios-simulator"} {
		var out, errOut bytes.Buffer
		status := execute(&env{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut}, []string{"build", "--target", target, project})
		message := out.String()
		if status != exitFail || !strings.Contains(message, "tested with Go 1.24.x, 1.25.x, 1.26.x only") {
			t.Errorf("%s: status %d, %s", target, status, message)
		}
		if strings.Contains(message, "ONEAPP") || strings.Contains(message, "checkgo") {
			t.Errorf("%s: the message points around the check: %s", target, message)
		}
	}
}
