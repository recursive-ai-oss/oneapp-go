package pack

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveModules(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module p\n\ngo 1.24\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "p.go"), []byte("package p\n\nimport _ \"example.invalid/x\"\n"), 0o644)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")
	// In a workspace the project is left alone.
	t.Setenv("GOWORK", filepath.Join(dir, "go.work"))
	if err := ResolveModules(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	// Outside one, go mod tidy runs and its failure is reported.
	t.Setenv("GOWORK", "off")
	var e *Error
	if err := ResolveModules(context.Background(), dir); !errors.As(err, &e) || e.Code != "modules_failed" {
		t.Fatal(err)
	}
}
