package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A program's components are registered for reload without a hand-kept list.
func TestGenerateRegistersReload(t *testing.T) {
	for pkg, want := range map[string]bool{"main": true, "parts": false} {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"go.mod":    "module example.org/demo\n",
			"card.go":   "package " + pkg + "\n\nimport \"recursiveai.org/go/oneui\"\n\ntype Card struct{ oneui.Base }\n",
			"Card.html": "<p>card</p>",
		} {
			os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
		}
		if code, out := run(t, "generate", "-dir", dir); code != 0 {
			t.Fatal(out)
		}
		b, err := os.ReadFile(filepath.Join(dir, reloadFile))
		if got := err == nil && strings.Contains(string(b), `RegisterReload("example.org/demo"`) && strings.Contains(string(b), "&Card{}"); got != want {
			t.Errorf("package %s: registration %v, want %v\n%s", pkg, got, want, b)
		}
		// With the component gone, so is the registration.
		os.Remove(filepath.Join(dir, "Card.html"))
		os.WriteFile(filepath.Join(dir, "card.go"), []byte("package "+pkg+"\n"), 0o644)
		run(t, "generate", "-dir", dir)
		if _, err := os.Stat(filepath.Join(dir, reloadFile)); err == nil {
			t.Errorf("package %s: the registration stayed", pkg)
		}
	}
}

// A template whose name differs from its type only in case generates nothing,
// and says so.
func TestGenerateWarnsOfAnUnusedTemplate(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":    "module example.org/demo\n",
		"card.go":   "package parts\n\nimport \"recursiveai.org/go/oneui\"\n\ntype Card struct{ oneui.Base }\n",
		"card.html": "<p>card</p>",
	} {
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	}
	var out, warnings bytes.Buffer
	code := execute(&env{stdin: strings.NewReader(""), stdout: &out, stderr: &warnings}, []string{"generate", "-dir", dir})
	if code != 0 || !strings.Contains(warnings.String(), "no component type is named card") {
		t.Errorf("code %d: %s%s", code, &out, &warnings)
	}
}
