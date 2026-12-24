// Package manifest reads, checks and signs the update manifest, and orders the
// versions it names.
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
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

// Release is what a manifest announces.
type Release struct {
	// App is the application id the release is for.
	App string `json:"app"`
	// Version is the release's version: up to four numbers, optionally a
	// pre-release label after "-".
	Version string `json:"version"`
	// MinimumVersion is the oldest version that may update in place; empty means any.
	MinimumVersion string `json:"minimumVersion,omitempty"`
	// Published is when the release was made, in RFC 3339 form.
	Published string `json:"published,omitempty"`
	// Notes is text for the person deciding whether to update.
	Notes string `json:"notes,omitempty"`
	// Files lists one download per installation form and processor.
	Files []File `json:"files"`
}

// File is one download of a release.
type File struct {
	// Target is the installation form: "appimage", "windows-folder", "msix" or "macos-app".
	Target string `json:"target"`
	// Arch is "x64" or "arm64".
	Arch string `json:"arch"`
	// URL is absolute, or relative to the manifest's address.
	URL string `json:"url"`
	// Size is the file's length in bytes.
	Size int64 `json:"size"`
	// SHA256 is the file's digest in hexadecimal.
	SHA256 string `json:"sha256"`
}

// envelope is the manifest file: the signature covers exactly the payload's bytes.
type envelope struct {
	Schema    int    `json:"schema"`
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

// The reasons a manifest or key is refused; package update names them.
var (
	ErrNoPublicKey  = errors.New("update: the build has no usable public key")
	ErrBadSignature = errors.New("update: the manifest's signature does not match")
	ErrBadManifest  = errors.New("update: the manifest is not valid")
)

// Limits on an untrusted manifest.
const (
	MaxSize       = 1 << 20 // bytes of the manifest file
	maxFiles      = 64
	maxNotes      = 64 << 10
	maxURL        = 2048
	maxFileSize   = 4 << 30 // bytes of one download
	signatureSize = 64      // r and s of an ECDSA P-256 signature, 32 bytes each
)

// ParsePublicKey reads a public key as `oneapp update-key` prints it: the
// base64 of an ECDSA P-256 SubjectPublicKeyInfo. The error matches ErrNoPublicKey.
func ParsePublicKey(s string) (*ecdsa.PublicKey, error) {
	if len(s) == 0 || len(s) > 1024 {
		return nil, ErrNoPublicKey
	}
	der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("%w: not base64", ErrNoPublicKey)
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoPublicKey, err)
	}
	ec, ok := k.(*ecdsa.PublicKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%w: not an ECDSA P-256 key", ErrNoPublicKey)
	}
	return ec, nil
}

// SignManifest returns the manifest file for r, signed with an ECDSA P-256 key.
// The release is checked as ParseManifest checks it, so what it returns parses.
func SignManifest(r *Release, key *ecdsa.PrivateKey) ([]byte, error) {
	if key == nil || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("update: the signing key must be ECDSA P-256")
	}
	if err := r.check(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(payload)
	x, y, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return nil, err
	}
	sig := make([]byte, signatureSize)
	x.FillBytes(sig[:32])
	y.FillBytes(sig[32:])
	out, err := json.Marshal(envelope{Schema: 1, Payload: payload, Signature: sig})
	if err == nil && len(out) > MaxSize {
		err = fmt.Errorf("%w: larger than 1 MiB", ErrBadManifest)
	}
	return out, err
}

// ReadUnverified returns the release a manifest file announces without looking
// at its signature, for tools that read back or rewrite their own manifests.
// Nothing to be installed may be taken from it: use ParseManifest. Errors match
// ErrBadManifest.
func ReadUnverified(data []byte) (*Release, error) {
	if len(data) > MaxSize {
		return nil, fmt.Errorf("%w: larger than 1 MiB", ErrBadManifest)
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil || e.Schema != 1 {
		return nil, fmt.Errorf("%w: not a schema 1 envelope", ErrBadManifest)
	}
	r := new(Release)
	if err := json.Unmarshal(e.Payload, r); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadManifest, err)
	}
	if err := r.check(); err != nil {
		return nil, err
	}
	return r, nil
}

// ParseManifest checks a manifest file's signature with key and returns the
// release it announces. The payload is not looked at before the signature holds.
// Errors match ErrBadSignature or ErrBadManifest.
func ParseManifest(data []byte, key *ecdsa.PublicKey) (*Release, error) {
	if key == nil {
		return nil, ErrNoPublicKey
	}
	if len(data) > MaxSize {
		return nil, fmt.Errorf("%w: larger than 1 MiB", ErrBadManifest)
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadManifest, err)
	}
	if e.Schema != 1 {
		return nil, fmt.Errorf("%w: schema %d is not known", ErrBadManifest, e.Schema)
	}
	if len(e.Signature) != signatureSize {
		return nil, ErrBadSignature
	}
	digest := sha256.Sum256(e.Payload)
	if !ecdsa.Verify(key, digest[:], new(big.Int).SetBytes(e.Signature[:32]), new(big.Int).SetBytes(e.Signature[32:])) {
		return nil, ErrBadSignature
	}
	r := new(Release)
	if err := json.Unmarshal(e.Payload, r); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadManifest, err)
	}
	if err := r.check(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Release) check() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: "+format, append([]any{ErrBadManifest}, a...)...)
	}
	if r.App == "" || len(r.App) > 255 {
		return bad("no application id")
	}
	if _, err := Parse(r.Version); err != nil {
		return bad("%v", err)
	}
	if r.MinimumVersion != "" {
		if _, err := Parse(r.MinimumVersion); err != nil {
			return bad("%v", err)
		}
	}
	if len(r.Notes) > maxNotes || len(r.Published) > 64 {
		return bad("notes or date too long")
	}
	if len(r.Files) > maxFiles {
		return bad("more than %d files", maxFiles)
	}
	for _, f := range r.Files {
		if len(f.Target) > 64 || len(f.Arch) > 64 || f.URL == "" || len(f.URL) > maxURL {
			return bad("a file without a usable target, arch or url")
		}
		if _, err := url.Parse(f.URL); err != nil {
			return bad("a file url that does not parse")
		}
		if f.Size <= 0 || f.Size > maxFileSize {
			return bad("a file size of %d", f.Size)
		}
		if d, err := hex.DecodeString(f.SHA256); err != nil || len(d) != sha256.Size {
			return bad("a file without a SHA-256")
		}
	}
	return nil
}
