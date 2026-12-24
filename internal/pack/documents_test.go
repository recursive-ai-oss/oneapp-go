package pack

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentTypes(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","documentTypes":[
		{"extension":".note","mimeType":"application/x-note","description":"A <note>"},{"extension":".txt","mimeType":"text/plain"}]}`), 0o644)
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	all, defined := p.mimeTypes()
	if strings.Join(all, " ") != "application/x-note text/plain" || strings.Join(defined, " ") != "application/x-note" {
		t.Fatal(all, defined)
	}
	x := p.mimePackage()
	if err := xml.Unmarshal(x, new(struct{})); err != nil || !strings.Contains(string(x), `<glob pattern="*.note"/>`) || strings.Contains(string(x), "text/plain") {
		t.Fatalf("%s %v", x, err)
	}
	if e := (Entry{Name: "a", Exec: "a", MimeTypes: all}).Text(); !strings.Contains(e, "\nMimeType=application/x-note;text/plain;\n") {
		t.Fatal(e)
	}

	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("PATH", dir) // no database tools
	list := filepath.Join(dir, "config", "mimeapps.list")
	os.MkdirAll(filepath.Dir(list), 0o755)
	os.WriteFile(list, []byte("[Added Associations]\ntext/plain=ed.desktop;\n[Default Applications]\ntext/plain=ed.desktop\napplication/x-note=old.desktop\n"), 0o644)
	if err := registerDocuments(context.Background(), "org.example.app", x, all, defined); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(list)
	want := "[Added Associations]\ntext/plain=ed.desktop;\n[Default Applications]\napplication/x-note=org.example.app.desktop\ntext/plain=ed.desktop\n"
	if string(b) != want || !fileExists(mimePackagePath("org.example.app")) {
		t.Fatalf("%q", b)
	}
	if err := registerDocuments(context.Background(), "org.example.app", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(list); strings.Contains(string(b), "org.example.app") || !strings.Contains(string(b), "text/plain=ed.desktop") || fileExists(mimePackagePath("org.example.app")) {
		t.Fatalf("after removal: %q", b)
	}
	for _, bad := range []string{`{"extension":"note","mimeType":"a/b"}`, `{"extension":".n","mimeType":"a/b;c"}`, `{"extension":".n","mimeType":"a/b"},{"extension":".N","mimeType":"a/b"}`} {
		os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","documentTypes":[`+bad+`]}`), 0o644)
		if _, err := Load(dir); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestURLSchemes(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	load := func(schemes string) (*Project, error) {
		os.WriteFile(filepath.Join(dir, File), []byte(`{"id":"org.example.app","urlSchemes":[`+schemes+`]}`), 0o644)
		return Load(dir)
	}
	for _, bad := range []string{`"https"`, `"MailTo"`, `"a b"`, `"1x"`, `""`} {
		if _, err := load(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
	p, err := load(`"Notes"`)
	if err != nil {
		t.Fatal(err)
	}
	all, defined := p.mimeTypes()
	if strings.Join(all, " ") != "x-scheme-handler/notes" || len(defined) != 0 || p.mimePackage() != nil {
		t.Fatal(all, defined)
	}
	if err := registerDocuments(context.Background(), p.ID, nil, all, defined); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "config", "mimeapps.list"))
	if !strings.Contains(string(b), "x-scheme-handler/notes=org.example.app.desktop") {
		t.Fatalf("%q", b)
	}
	p.LocationUsage = "to show <you>"
	if l := string(infoPlist(p, "")); !strings.Contains(l, "<key>NSLocationUsageDescription</key>\n\t<string>to show &lt;you&gt;</string>") {
		t.Error(l)
	}
	for name, text := range map[string]string{
		"msix":  string(msixManifest(p, "Id", "1.0.0.0", "x64", "CN=x", "a.exe")),
		"plist": string(infoPlist(p, "")),
	} {
		if err := xml.Unmarshal([]byte(text), new(struct{})); err != nil || !strings.Contains(text, "notes") {
			t.Errorf("%s: %v\n%s", name, err, text)
		}
	}
}
