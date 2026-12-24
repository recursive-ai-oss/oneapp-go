package pack

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildUsesPrebuiltWindowsProgram(t *testing.T) {
	dir := t.TempDir()
	pre := filepath.Join(dir, "pre.exe")
	want := []byte("MZ prebuilt program")
	if err := os.WriteFile(pre, want, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONEAPP_PREBUILT_EXE", pre)
	out := filepath.Join(dir, "out.exe")
	// The Dir holds no Go module: a build would fail.
	if err := Build(context.Background(), BuildOptions{Dir: dir, Output: out, GOOS: "windows"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	if !bytes.Equal(got, want) {
		t.Fatalf("output %q, want the prebuilt program", got)
	}
	t.Setenv("ONEAPP_PREBUILT_EXE", filepath.Join(dir, "missing.exe"))
	var e *Error
	if err := Build(context.Background(), BuildOptions{Dir: dir, Output: out, GOOS: "windows"}); !asError(err, &e) || e.Code != "build_failed" {
		t.Fatalf("missing prebuilt: %v", err)
	}
}

func asError(err error, e **Error) bool {
	x, ok := err.(*Error)
	if ok {
		*e = x
	}
	return ok
}
