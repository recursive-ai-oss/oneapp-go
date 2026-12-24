package pack

import (
	"encoding/binary"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacBundleFiles(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "A & B.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &Project{ID: "org.example.a", Name: "A & B", Version: "1.2.3", PackageName: "a"}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), infoPlist(p, "AppIcon"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := bundleID(app); got != p.ID {
		t.Fatalf("bundleID = %q", got)
	}
	// Uninstall removes only bundles of the identifier.
	if _, err := uninstallMac("org.example.other", dir); err == nil {
		t.Fatal("removed another application")
	}
	if _, err := os.Stat(app); err != nil {
		t.Fatal(err)
	}
	if r, err := uninstallMac(p.ID, dir); err != nil || len(r.Removed) != 1 {
		t.Fatalf("uninstall: %v %v", r, err)
	}

	b, err := encodeICNS(image.NewNRGBA(image.Rect(0, 0, 64, 64)))
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:])) != len(b) {
		t.Fatalf("icns header %q, %d bytes", b[:8], len(b))
	}
	var kinds []string
	for i := 8; i < len(b); i += int(binary.BigEndian.Uint32(b[i+4:])) {
		kinds = append(kinds, string(b[i:i+4]))
	}
	if len(kinds) != 5 { // 16, 32, 64, 16@2x, 32@2x
		t.Fatalf("entries %v", kinds)
	}
}

func TestMacSigningSettings(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "signing.json")
	if err := os.WriteFile(cfg, []byte(`{"notaryKey":"file-key.p8","notaryKeyId":"I","notaryIssuer":"S","identity":"file-identity"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONEAPP_SIGNING_CONFIG", cfg)
	for _, k := range []string{"ONEAPP_SIGN_IDENTITY", "ONEAPP_NOTARY_KEY", "ONEAPP_NOTARY_KEY_ID", "ONEAPP_NOTARY_ISSUER"} {
		t.Setenv(k, "")
	}
	p := &Project{}
	code := func(o MacOptions) string {
		_, err := planMac(p, o)
		var e *Error
		if errors.As(err, &e) {
			return e.Code
		}
		return ""
	}
	// A key file the signing file names is beside it.
	if _, err := planMac(p, MacOptions{}); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, "file-key.p8")) {
		t.Errorf("missing key file: %v", err)
	}
	if c := code(MacOptions{Identity: "-"}); c != "notary_needs_identity" {
		t.Errorf("ad hoc: %q", c)
	}
	if plan, err := planMac(p, MacOptions{NoNotarize: true}); err != nil || plan.identity != "file-identity" {
		t.Errorf("plan %+v %v", plan, err)
	}
	p.SignIdentity = "project-identity"
	t.Setenv("ONEAPP_SIGN_IDENTITY", "env-identity")
	if plan, _ := planMac(p, MacOptions{NoNotarize: true}); plan.identity != "env-identity" {
		t.Errorf("environment: %q", plan.identity)
	}
	t.Setenv("ONEAPP_SIGNING_CONFIG", filepath.Join(dir, "none.json"))
	if c := code(MacOptions{NotaryKeyID: "I"}); c != "notary_incomplete" {
		t.Errorf("incomplete: %q", c)
	}
}

func FuzzPlistID(f *testing.F) {
	f.Add(string(infoPlist(&Project{ID: "org.example.a", Name: "A", Version: "1", PackageName: "a"}, "")))
	f.Add("<plist><dict><key>CFBundleIdentifier</key><dict/></dict></plist>")
	f.Fuzz(func(t *testing.T, s string) { plistID(strings.NewReader(s)) })
}
