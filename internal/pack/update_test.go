package pack

import (
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"runtime"
	"strings"
	"testing"
)

func TestUpdateKeyAndManifest(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "signing.json")
	os.WriteFile(config, []byte(`{"timestampUrl":"http://example.org"}`), 0o644)
	t.Setenv("ONEAPP_SIGNING_CONFIG", config)
	t.Setenv("ONEAPP_UPDATE_KEY", "")
	t.Setenv("ONEAPP_UPDATE_KEY_DATA", "")
	k, err := UpdateKey(false)
	if err != nil || !k.Created {
		t.Fatal(k, err)
	}
	again, err := UpdateKey(false)
	if err != nil || again.Created || again.PublicKey != k.PublicKey {
		t.Fatal("a second run must keep the key", again, err)
	}
	if b, _ := os.ReadFile(config); !strings.Contains(string(b), "timestampUrl") || !strings.Contains(string(b), "update-key.pk8") {
		t.Fatalf("signing.json: %s", b)
	}
	if st, _ := os.Stat(k.File); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", st.Mode())
	}
	p := &Project{ID: "org.example.app", Version: "2.0.0", UpdateURL: "https://example.org/update.json", UpdateKey: k.PublicKey}
	if err := p.checkUpdate(); err != nil {
		t.Fatal(err)
	}
	key, err := manifestSigner(p, "appimage", ManifestOptions{Write: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64", "amd64"} {
		pkg := filepath.Join(dir, "App "+arch+".AppImage")
		os.WriteFile(pkg, []byte(arch), 0o755)
		if _, err := writeManifest(p, ManifestOptions{}, key, "appimage", arch, pkg); err != nil {
			t.Fatal(err)
		}
	}
	pub, _ := manifest.ParsePublicKey(k.PublicKey)
	r, err := readManifest(filepath.Join(dir, "update.json"), pub)
	if err != nil || len(r.Files) != 2 || r.Files[1].Arch != "x64" || r.Files[1].URL != "App%20amd64.AppImage" || r.Files[0].Arch != "arm64" {
		t.Fatalf("%+v %v", r, err)
	}
	other, err := UpdateKey(true)
	if err != nil || other.PublicKey == k.PublicKey {
		t.Fatal("--force makes a new key", err)
	}
	if _, err := manifestSigner(p, "appimage", ManifestOptions{}); err == nil || !strings.Contains(err.Error(), "update_key_mismatch") {
		t.Fatalf("a key the app does not know: %v", err)
	}
	if _, err := manifestSigner(p, "deb", ManifestOptions{}); err == nil {
		t.Fatal("a deb has no manifest target")
	}
}

func FuzzParsePrivateKey(f *testing.F) {
	f.Add([]byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"))
	f.Add([]byte("MIGHAgEAMBMGByqGSM49"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) <= maxKeyFile {
			parsePrivateKey(b)
		}
	})
}
