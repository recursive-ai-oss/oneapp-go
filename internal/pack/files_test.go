package pack

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]os.FileMode) {
	t.Helper()
	for name, mode := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("content of "+name), mode); err != nil {
			t.Fatal(err)
		}
		os.Chmod(p, mode)
	}
}

func TestBundledFiles(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]os.FileMode{
		"helper/recorder":    0o755,
		"helper/notes.txt":   0o600,
		"data/a.bin":         0o644,
		"data/sub/b.bin":     0o644,
		"data/sub/tool.sh":   0o700,
		"models/small.model": 0o644,
		"models/large.model": 0o644,
		"models/readme.txt":  0o644,
	})
	p := &Project{Dir: dir, Files: []FileSpec{
		{Src: "helper/recorder"},                     // keeps its name
		{Src: "helper/notes.txt", Dst: "docs/n.txt"}, // renamed
		{Src: "data", Dst: "share"},                  // a folder
		{Src: "models/*.model", Dst: "m/"},           // a pattern
	}}
	got, err := p.BundledFiles("prog")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	modes := map[string]int64{}
	for _, f := range got {
		names = append(names, f.Path)
		modes[f.Path] = f.Mode
	}
	want := "docs/n.txt m/large.model m/small.model recorder share/a.bin share/sub/b.bin share/sub/tool.sh"
	if strings.Join(names, " ") != want {
		t.Fatalf("paths = %v\nwant   %s", names, want)
	}
	// Windows file systems keep no executable bit, so every source file reads
	// as plain there and is packaged 0644.
	exe := int64(0o755)
	if runtime.GOOS == "windows" {
		exe = 0o644
	}
	if modes["recorder"] != exe || modes["share/sub/tool.sh"] != exe || modes["docs/n.txt"] != 0o644 || modes["share/a.bin"] != 0o644 {
		t.Errorf("modes = %v", modes)
	}
	if string(got[3].Data) != "content of helper/recorder" {
		t.Errorf("data = %q", got[3].Data)
	}
}

func TestBundledFilesErrors(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]os.FileMode{"a": 0o644, "b/a": 0o644})
	for name, c := range map[string]struct {
		files []FileSpec
		code  string
	}{
		"no src":       {[]FileSpec{{}}, "files_invalid"},
		"missing":      {[]FileSpec{{Src: "nope"}}, "files_missing"},
		"no match":     {[]FileSpec{{Src: "nope*"}}, "files_missing"},
		"climbing dst": {[]FileSpec{{Src: "a", Dst: "../x"}}, "files_invalid"},
		"absolute dst": {[]FileSpec{{Src: "a", Dst: "/etc/x"}}, "files_invalid"},
		"clash":        {[]FileSpec{{Src: "a"}, {Src: "b/a", Dst: "a"}}, "files_conflict"},
		"reserved":     {[]FileSpec{{Src: "a", Dst: "prog"}}, "files_conflict"},
	} {
		p := &Project{Dir: dir, Files: c.files}
		_, err := p.BundledFiles("prog")
		var pe *Error
		if !errors.As(err, &pe) || pe.Code != c.code || !pe.Usage {
			t.Errorf("%s: err = %v, want code %s", name, err, c.code)
		}
	}
}

func TestLoadFiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","files":[{"src":"bin/rec","dst":"rec"}]}`), 0o644)
	p, err := Load(dir)
	if err != nil || len(p.Files) != 1 || p.Files[0].Dst != "rec" {
		t.Fatalf("files: %+v, %v", p, err)
	}
}

// packageProject makes a one-file Go program with a bundled helper and
// returns the project folder.
func packageProject(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off") // the program is its own module
	dir := t.TempDir()
	writeTree(t, dir, map[string]os.FileMode{"helper/recorder": 0o755, "helper/model.bin": 0o644})
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.org/app\n\ngo 1.24\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "icon.png"), pngBytes(), 0o644)
	os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","name":"Example","maintainer":"A <a@example.org>","icon":"icon.png",
		"files":[{"src":"helper/recorder"},{"src":"helper/model.bin","dst":"models/model.bin"}]}`), 0o644)
	return dir
}

func checkBundled(t *testing.T, root string) {
	t.Helper()
	for name, mode := range map[string]os.FileMode{"recorder": 0o755, "models/model.bin": 0o644} {
		st, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatalf("%s missing: %v", name, err)
		}
		if st.Mode().Perm() != mode {
			t.Errorf("%s mode %v, want %v", name, st.Mode().Perm(), mode)
		}
	}
	b, _ := os.ReadFile(filepath.Join(root, "recorder"))
	if string(b) != "content of helper/recorder" {
		t.Errorf("recorder content %q", b)
	}
}

// A deb carries the files beside the program in /usr/lib/<package>.
func TestPackageDebCarriesFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dpkg, err := exec.LookPath("dpkg-deb")
	if err != nil {
		t.Skip("dpkg-deb is not installed")
	}
	dir := packageProject(t)
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "deb", Output: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	x := t.TempDir()
	if out, err := exec.Command(dpkg, "-x", res.File, x).CombinedOutput(); err != nil {
		t.Fatalf("dpkg-deb -x: %v\n%s", err, out)
	}
	checkBundled(t, filepath.Join(x, "usr", "lib", "app"))
	if _, err := os.Stat(filepath.Join(x, "usr", "lib", "app", "app")); err != nil {
		t.Errorf("program missing: %v", err)
	}
}

// An AppImage carries them in usr/bin of its image, beside the program.
func TestPackageAppImageCarriesFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir := packageProject(t)
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "appimage", Output: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	x := t.TempDir()
	cmd := exec.Command(res.File, "--appimage-extract")
	cmd.Dir = x
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("--appimage-extract: %v\n%s", err, out)
	}
	checkBundled(t, filepath.Join(x, "squashfs-root", "usr", "bin"))
}

// A web package puts them beside app.wasm and refuses to replace a file it writes.
func TestPackageWebCarriesFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	dir := packageProject(t)
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "web", Output: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	checkBundled(t, res.Folder)
	os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","files":[{"src":"helper/recorder","dst":"app.wasm"}]}`), 0o644)
	if _, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "web", Output: filepath.Join(dir, "out2")}); err == nil {
		t.Error("a file replacing app.wasm was accepted")
	}
}

func pngBytes() []byte {
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x10\x00\x00\x00\x10\x08\x06\x00\x00\x00\x1f\xf3\xffa\x00\x00\x00\x00IEND\xaeB`\x82")
}
