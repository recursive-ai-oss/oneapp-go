package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := execute(&env{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut}, args)
	return code, out.String()
}

func TestNewWritesProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "demo")
	code, out := run(t, "new", dir, "--no-generate", "--app-id", "org.example.demo", "--oneapp-version", "1.2.1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var res struct {
		Name, AppID, OneappVersion string
		Files                      []string
	}
	json.Unmarshal([]byte(out), &res)
	if res.Name != "demo" || res.AppID != "org.example.demo" || res.OneappVersion != "v1.2.1" {
		t.Fatalf("answer %s", out)
	}
	mod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if !strings.Contains(string(mod), "recursiveai.org/go/oneapp v1.2.1") {
		t.Fatalf("go.mod:\n%s", mod)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "oneapp.json")); !strings.Contains(string(b), "org.example.demo") {
		t.Fatalf("oneapp.json:\n%s", b)
	}
	// A second run does not overwrite without --force.
	if code, _ := run(t, "new", dir, "--no-generate"); code != 2 {
		t.Fatalf("second run exit %d, want 2", code)
	}
}

func TestNewRefusesBadID(t *testing.T) {
	if code, out := run(t, "new", filepath.Join(t.TempDir(), "x"), "--no-generate", "--app-id", "nodots"); code != 2 || !strings.Contains(out, "reverse-DNS") {
		t.Fatalf("exit %d: %s", code, out)
	}
}

func TestReadInfoRejects(t *testing.T) {
	f := filepath.Join(t.TempDir(), "i.json")
	os.WriteFile(f, []byte(`{"pid": 1}`), 0o600)
	if _, err := readInfo(f); err == nil {
		t.Fatal("a discovery file without an address is accepted")
	}
	os.WriteFile(f, []byte(`{"pid": 5, "address": "unix:/x.sock"}`), 0o600)
	if tg, err := readInfo(f); err != nil || tg.PID != 5 {
		t.Fatalf("%+v %v", tg, err)
	}
}

func FuzzReadInfo(f *testing.F) {
	f.Add([]byte(`{"pid": 5, "address": "tcp:127.0.0.1:1", "token": "t"}`))
	f.Add([]byte(`{"address": 5}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		p := filepath.Join(t.TempDir(), "i.json")
		os.WriteFile(p, b, 0o600)
		if tg, err := readInfo(p); err == nil && tg.Address == "" {
			t.Fatal("accepted with no address")
		}
	})
}

// Without flags the project is named after its folder and the id follows.
func TestNewDefaults(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "MyApp")
	if code, out := run(t, "new", dir, "--no-generate"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	for file, want := range map[string]string{"go.mod": "module MyApp\n", "oneapp.json": `"id": "dev.example.myapp"`, "main.go": "oneapp.WithProject(project)"} {
		if b, _ := os.ReadFile(filepath.Join(dir, file)); !strings.Contains(string(b), want) {
			t.Errorf("%s lacks %q:\n%s", file, want, b)
		}
	}
}
