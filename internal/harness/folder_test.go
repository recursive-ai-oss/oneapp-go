package harness

import (
	"os"
	"path/filepath"
	"testing"
)

// A second start finds the folder the first one made and must accept it.
func TestFolder(t *testing.T) {
	tmp, err := os.MkdirTemp("", "h") // short: the socket path has a limit
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, tmp)
	}
	first, err := PrivateFolder()
	if err != nil {
		t.Fatal(err)
	}
	second, err := PrivateFolder()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("%q then %q", first, second)
	}
	if p := filepath.Dir(first); p != tmp && p != filepath.Clean("/tmp") {
		t.Fatalf("folder %q is not directly in the temp folder", first)
	}
}
