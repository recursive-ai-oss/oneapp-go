package update

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"testing"
)

func archiveOf(t *testing.T, files map[string]string) (string, *manifest.File) {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, text := range files {
		e, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		e.Write([]byte(text))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "a.zip")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b.Bytes())
	return path, &manifest.File{Size: int64(b.Len()), SHA256: hex.EncodeToString(sum[:])}
}

func installed(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"app.exe": "one", "uninstall.ps1": "keep"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func textOf(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return string(b)
}

func TestReplaceFolder(t *testing.T) {
	dir := installed(t)
	from, f := archiveOf(t, map[string]string{"app.exe": "two", "data/x.txt": "new"})
	if err := replaceFolder(dir, "app.exe", from, f); err != nil {
		t.Fatal(err)
	}
	if textOf(dir, "app.exe") != "two" || textOf(dir, "data/x.txt") != "new" || textOf(dir, "uninstall.ps1") != "keep" {
		t.Fatal("the new files are not in place")
	}
	if textOf(dir, oldFolder+"/app.exe") != "one" {
		t.Fatal("the replaced program is not kept for the next start to remove")
	}
	if _, err := os.Stat(filepath.Join(dir, newFolder)); !os.IsNotExist(err) {
		t.Fatal("the unpacked files are left behind")
	}
}

// A download that fails half way, or names a file outside the folder, leaves
// the installed version as it was.
func TestReplaceFolderRefuses(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"outside":       {"app.exe": "two", "../escape": "x"},
		"own folder":    {"app.exe": "two", oldFolder + "/app.exe": "x"},
		"no program":    {"other.exe": "two"},
		"over a folder": {"app.exe": "two", "sub": "x"},
	} {
		dir := installed(t)
		if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		from, f := archiveOf(t, files)
		if err := replaceFolder(dir, "app.exe", from, f); !errors.Is(err, ErrInstall) {
			t.Errorf("%s: %v", name, err)
		}
		if textOf(dir, "app.exe") != "one" {
			t.Errorf("%s: the program changed", name)
		}
	}
	dir := installed(t)
	from, f := archiveOf(t, map[string]string{"app.exe": "two"})
	f.SHA256 = hex.EncodeToString(make([]byte, 32))
	if err := replaceFolder(dir, "app.exe", from, f); !errors.Is(err, ErrDownloadMismatch) || textOf(dir, "app.exe") != "one" {
		t.Fatalf("a changed download: %v", err)
	}
}

func TestPackageFamily(t *testing.T) {
	if got := packageFamily(`C:\Program Files\WindowsApps\org.example.App_1.0.0.0_x64__8wekyb3d8bbwe\App.exe`); got != "org.example.App_8wekyb3d8bbwe" {
		t.Fatal(got)
	}
	if got := packageFamily(`C:\Users\a\AppData\Local\Programs\app\app.exe`); got != "" {
		t.Fatal(got)
	}
}
