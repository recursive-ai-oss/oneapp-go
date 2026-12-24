package pack

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"slices"
	"strings"
	"time"
)

func (p *Project) checkUpdate() error {
	if p.UpdateURL == "" {
		return nil
	}
	u, err := url.Parse(p.UpdateURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(p.UpdateURL, " \t\r\n\"'\\") {
		return projectErr("invalid_update_url", "updateUrl %q must be an http or https address without spaces or quotes", p.UpdateURL)
	}
	if _, err := manifest.ParsePublicKey(p.UpdateKey); err != nil || strings.ContainsAny(p.UpdateKey, " \t\r\n") {
		return projectErr("update_key_required", "updateUrl needs \"updateKey\", the public key that `oneapp update-key` prints")
	}
	return nil
}

// stamp is the linker settings that tell the program's updater what it is.
func (p *Project) stamp() []string {
	if p.UpdateURL == "" {
		return nil
	}
	const x = "-X=recursiveai.org/go/oneapp/update."
	return []string{x + "buildAppID=" + p.ID, x + "buildVersion=" + p.Version, x + "buildURL=" + p.UpdateURL, x + "buildPublicKey=" + p.UpdateKey}
}

// UpdateKeyResult is what UpdateKey made or found.
type UpdateKeyResult struct {
	PublicKey string `json:"publicKey"`
	File      string `json:"file"`
	Created   bool   `json:"created"`
}

// maxKeyFile bounds a private key file.
const maxKeyFile = 16 << 10

// UpdateKey makes the signing key for update manifests, update-key.pk8 beside
// signing.json, and records it there. An existing key is kept unless force is
// set: apps built with its public key accept nothing signed by another.
func UpdateKey(force bool) (*UpdateKeyResult, error) {
	config := signingFilePath()
	if config == "" {
		return nil, &Error{Code: "signing_config_invalid", Message: "no configuration folder; set ONEAPP_SIGNING_CONFIG"}
	}
	file, err := filepath.Abs(filepath.Join(filepath.Dir(config), "update-key.pk8"))
	if err != nil {
		return nil, err
	}
	settings := map[string]any{}
	if b, err := os.ReadFile(config); err == nil {
		if err := json.Unmarshal(b, &settings); err != nil || settings == nil {
			return nil, &Error{Code: "signing_config_invalid", Message: config + " is not a JSON object; fix or remove it", Usage: true}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	res := &UpdateKeyResult{File: file}
	var key *ecdsa.PrivateKey
	if _, err := os.Stat(file); err == nil && !force {
		if key, err = readKeyFile(file); err != nil {
			return nil, err
		}
	} else {
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return nil, err
		}
		// A fresh file, so the mode is ours even over an older one.
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			return nil, err
		}
		res.Created = true
	}
	if res.PublicKey, err = publicKeyText(key); err != nil {
		return nil, err
	}
	settings["updateKey"] = file
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, err
	}
	// The file may hold a certificate password.
	return res, replaceFile(config, append(b, '\n'), 0o600)
}

func publicKeyText(key *ecdsa.PrivateKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

func readKeyFile(path string) (*ecdsa.PrivateKey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, &Error{Code: "update_key_missing", Message: "the update key cannot be read: " + err.Error(), Usage: true}
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
	if err != nil {
		return nil, err
	}
	return parsePrivateKey(b)
}

// parsePrivateKey reads a PKCS #8 ECDSA P-256 key in PEM, base64 or DER form.
func parsePrivateKey(b []byte) (*ecdsa.PrivateKey, error) {
	bad := &Error{Code: "update_key_invalid", Message: "the update key is not a PKCS #8 ECDSA P-256 private key; make one with `oneapp update-key`", Usage: true}
	if block, _ := pem.Decode(b); block != nil {
		b = block.Bytes
	} else if der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b))); err == nil {
		b = der
	}
	k, err := x509.ParsePKCS8PrivateKey(b)
	if err != nil {
		return nil, bad
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, bad
	}
	return ec, nil
}

// ManifestOptions asks Package to add the package to a signed update.json
// beside it.
type ManifestOptions struct {
	// Write turns the manifest on.
	Write bool
	// Base is where the packages are served; empty means the manifest's own folder.
	Base string
	// Notes is the release's text, or "@file" to read it.
	Notes string
	// MinVersion is the oldest version that may update in place.
	MinVersion string
	// Key is the private key file; default ONEAPP_UPDATE_KEY,
	// ONEAPP_UPDATE_KEY_DATA, then signing.json's updateKey.
	Key string
}

// manifestName is the file the manifest is written to.
const manifestName = "update.json"

func manifestKey(o ManifestOptions) (*ecdsa.PrivateKey, error) {
	if o.Key != "" {
		return readKeyFile(o.Key)
	}
	if v := os.Getenv("ONEAPP_UPDATE_KEY"); v != "" {
		return readKeyFile(v)
	}
	if v := os.Getenv("ONEAPP_UPDATE_KEY_DATA"); v != "" {
		return parsePrivateKey([]byte(v))
	}
	file, dir, err := readSigningFile()
	if err != nil {
		return nil, err
	}
	if file.UpdateKey != "" {
		return readKeyFile(setting{value: file.UpdateKey, base: dir}.path())
	}
	return nil, &Error{Code: "update_key_missing", Message: "there is no key to sign the manifest with; run `oneapp update-key` or set ONEAPP_UPDATE_KEY", Usage: true}
}

// manifestSigner checks, before anything is built, that a manifest can be
// written and that the app will accept it.
func manifestSigner(p *Project, format string, o ManifestOptions) (*ecdsa.PrivateKey, error) {
	if format != "appimage" && format != "msix" && format != "zip" {
		return nil, &Error{Code: "no_update_target", Message: "--update-manifest goes with --format appimage, msix or zip; other installations are updated by their package manager", Usage: true}
	}
	if p.UpdateURL == "" {
		return nil, projectErr("update_url_required", "--update-manifest needs \"updateUrl\" in %s, the address the app reads the manifest from", File)
	}
	key, err := manifestKey(o)
	if err != nil {
		return nil, err
	}
	pub, err := publicKeyText(key)
	if err != nil {
		return nil, err
	}
	if pub != p.UpdateKey {
		return nil, projectErr("update_key_mismatch", "the signing key does not belong to \"updateKey\"; the app would refuse the manifest")
	}
	return key, nil
}

// writeManifest adds the package just written to update.json in its folder. A
// manifest of the same version keeps its other files; any other is replaced.
func writeManifest(p *Project, o ManifestOptions, key *ecdsa.PrivateKey, target, goarch, pkg string) (string, error) {
	f, err := os.Open(pkg)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}
	notes := o.Notes
	if name, ok := strings.CutPrefix(notes, "@"); ok {
		b, err := os.ReadFile(name)
		if err != nil {
			return "", &Error{Code: "notes_unreadable", Message: err.Error(), Usage: true}
		}
		notes = string(b)
	}
	ref := url.PathEscape(filepath.Base(pkg))
	if o.Base != "" {
		ref = strings.TrimSuffix(o.Base, "/") + "/" + ref
	}
	min := o.MinVersion
	if min == "" {
		min = p.UpdateMinVersion
	}
	r := &manifest.Release{App: p.ID, Version: p.Version, MinimumVersion: min, Notes: notes, Published: time.Now().UTC().Format(time.RFC3339)}
	path := filepath.Join(filepath.Dir(pkg), manifestName)
	if old, err := readManifest(path, &key.PublicKey); err == nil && old.App == r.App && old.Version == r.Version {
		r.Files = old.Files
		if r.Notes == "" {
			r.Notes = old.Notes
		}
	}
	arch := goarch
	if arch == "amd64" {
		arch = "x64"
	}
	r.Files = slices.DeleteFunc(r.Files, func(f manifest.File) bool { return f.Target == target && f.Arch == arch })
	r.Files = append(r.Files, manifest.File{Target: target, Arch: arch, URL: ref, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))})
	data, err := manifest.SignManifest(r, key)
	if err != nil {
		return "", &Error{Code: "manifest_failed", Message: err.Error(), Usage: true}
	}
	return path, replaceFile(path, data, 0o644)
}

func readManifest(path string, key *ecdsa.PublicKey) (*manifest.Release, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, manifest.MaxSize+1))
	if err != nil {
		return nil, err
	}
	return manifest.ParseManifest(b, key)
}
