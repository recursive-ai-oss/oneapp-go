package pack

import (
	"crypto/rsa"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// testPFX makes a self-signed code-signing certificate with the openssl
// command (an independent writer of PKCS #12) and exports it with the given
// extra arguments. The test is skipped where openssl is not installed.
func testPFX(t *testing.T, password string, extra ...string) string {
	t.Helper()
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("openssl is not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command(openssl, args...).CombinedOutput(); err != nil {
			t.Skipf("openssl %v: %v\n%s", args, err, out)
		}
	}
	run("req", "-x509", "-newkey", "rsa:2048", "-nodes", "-keyout", filepath.Join(dir, "k.pem"), "-out", filepath.Join(dir, "c.pem"),
		"-subj", "/CN=Test Signer/O=Example", "-days", "30", "-addext", "extendedKeyUsage=codeSigning")
	args := append([]string{"pkcs12", "-export", "-inkey", filepath.Join(dir, "k.pem"), "-in", filepath.Join(dir, "c.pem"),
		"-out", filepath.Join(dir, "t.pfx"), "-passout", "pass:" + password}, extra...)
	run(args...)
	return filepath.Join(dir, "t.pfx")
}

func TestParsePFX(t *testing.T) {
	for name, extra := range map[string][]string{
		"modern (PBES2, AES-256)": nil,
		"legacy (3DES, RC2-40)":   {"-legacy"},
		"3DES certificates":       {"-certpbe", "PBE-SHA1-3DES", "-keypbe", "PBE-SHA1-3DES", "-macalg", "sha1", "-legacy"},
	} {
		t.Run(name, func(t *testing.T) {
			file := testPFX(t, "secret", extra...)
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			certs, key, err := ParsePFX(b, "secret")
			if err != nil {
				t.Fatal(err)
			}
			if len(certs) != 1 || certs[0].Subject.CommonName != "Test Signer" {
				t.Fatalf("certificates %v", certs)
			}
			k, ok := key.(*rsa.PrivateKey)
			if !ok || !k.PublicKey.Equal(certs[0].PublicKey) {
				t.Fatalf("key %T does not match the certificate", key)
			}
			if _, _, err := ParsePFX(b, "wrong"); !errors.Is(err, errPFXPassword) {
				t.Fatalf("wrong password: %v", err)
			}
			if _, _, err := ParsePFX(b, ""); !errors.Is(err, errPFXPassword) {
				t.Fatalf("no password: %v", err)
			}
		})
	}
}

func TestParsePFXEmptyPassword(t *testing.T) {
	file := testPFX(t, "")
	b, _ := os.ReadFile(file)
	if certs, key, err := ParsePFX(b, ""); err != nil || len(certs) != 1 || key == nil {
		t.Fatalf("%v %v %v", certs, key, err)
	}
}

func TestParsePFXRejectsGarbage(t *testing.T) {
	for _, in := range [][]byte{nil, []byte("hello"), {0x30, 0x03, 0x02, 0x01, 0x03}, make([]byte, maxPFXSize+1)} {
		if _, _, err := ParsePFX(in, "x"); err == nil {
			t.Errorf("%d bytes accepted", len(in))
		}
	}
}

func FuzzParsePFX(f *testing.F) {
	f.Add([]byte{0x30, 0x00})
	f.Add([]byte{0x30, 0x0a, 0x02, 0x01, 0x03, 0x30, 0x05, 0x06, 0x03, 0x2a, 0x86, 0x48})
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _, _ = ParsePFX(b, "secret")
	})
}
