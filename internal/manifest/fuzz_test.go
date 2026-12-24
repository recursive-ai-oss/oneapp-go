package manifest

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"testing"
)

// FuzzParseManifest reads data as a manifest file and, signed properly, as a
// payload, so the parser behind the signature check is reached too.
func FuzzParseManifest(f *testing.F) {
	key, _ := testKey(f)
	m, err := SignManifest(release("2.0.0", []byte("x")), key)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(m)
	payload, _ := json.Marshal(release("1.2.3-rc.1", []byte("x")))
	f.Add(payload)
	f.Add([]byte(`{"schema":1,"payload":"e30=","signature":"AA=="}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if r, err := ReadUnverified(data); err == nil && r.check() != nil {
			t.Fatal("read a release it rejects")
		}
		if r, err := ParseManifest(data, &key.PublicKey); err == nil && r.check() != nil {
			t.Fatal("accepted a release it rejects")
		}
		if len(data) > MaxSize/2 {
			return
		}
		digest := sha256.Sum256(data)
		x, y, err := ecdsa.Sign(rand.Reader, key, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		sig := make([]byte, 64)
		x.FillBytes(sig[:32])
		y.FillBytes(sig[32:])
		signed, _ := json.Marshal(envelope{Schema: 1, Payload: data, Signature: sig})
		r, err := ParseManifest(signed, &key.PublicKey)
		if err != nil {
			return
		}
		v, err := Parse(r.Version)
		if err != nil || v.Compare(v) != 0 {
			t.Fatalf("version %q", r.Version)
		}
	})
}

func BenchmarkParseManifest(b *testing.B) {
	key, _ := testKey(b)
	m, err := SignManifest(release("2.0.0", []byte("x")), key)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := ParseManifest(m, &key.PublicKey); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		ParseManifest(m, &key.PublicKey)
	}
}
