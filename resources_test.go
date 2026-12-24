package oneapp

import (
	"path/filepath"
	"testing"
)

func TestResourceDir(t *testing.T) {
	d, err := ResourceDir()
	if err != nil || !filepath.IsAbs(d) {
		t.Fatalf("ResourceDir = %q, %v", d, err)
	}
	t.Setenv(ResourceDirEnv, "/opt/app/res")
	p, err := ResourcePath("models/small.bin")
	if err != nil || p != filepath.FromSlash("/opt/app/res/models/small.bin") {
		t.Fatalf("ResourcePath = %q, %v", p, err)
	}
}
