package manifest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func testKey(t testing.TB) (*ecdsa.PrivateKey, string) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k, base64.StdEncoding.EncodeToString(der)
}

func release(version string, data []byte) *Release {
	sum := sha256.Sum256(data)
	return &Release{App: "org.example.app", Version: version, Files: []File{
		{Target: "appimage", Arch: "x64", URL: "app.bin", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}}}
}

func TestSignature(t *testing.T) {
	key, pub := testKey(t)
	_, otherPub := testKey(t)
	m, err := SignManifest(release("2.0.0", []byte("x")), key)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ParsePublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseManifest(m, k); err != nil {
		t.Fatal(err)
	}
	other, _ := ParsePublicKey(otherPub)
	if _, err := ParseManifest(m, other); !errors.Is(err, ErrBadSignature) {
		t.Errorf("other key: %v", err)
	}
	var e envelope
	json.Unmarshal(m, &e)
	e.Payload = []byte(strings.Replace(string(e.Payload), "2.0.0", "3.0.0", 1))
	changed, _ := json.Marshal(e)
	if _, err := ParseManifest(changed, k); !errors.Is(err, ErrBadSignature) {
		t.Errorf("changed payload: %v", err)
	}
	e.Signature = nil
	unsigned, _ := json.Marshal(e)
	if _, err := ParseManifest(unsigned, k); !errors.Is(err, ErrBadSignature) {
		t.Errorf("unsigned: %v", err)
	}
	if _, err := ParseManifest(make([]byte, MaxSize+1), k); !errors.Is(err, ErrBadManifest) {
		t.Errorf("large: %v", err)
	}
	if _, err := ParsePublicKey("AAAA"); !errors.Is(err, ErrNoPublicKey) {
		t.Errorf("key: %v", err)
	}
}
