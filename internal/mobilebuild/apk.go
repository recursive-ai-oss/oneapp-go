package mobilebuild

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

type apkFile struct {
	name string
	data []byte
	// stored files are not compressed and start on a multiple of this many
	// bytes, so the system can map them straight from the APK.
	align int
}

// zipAPK writes the archive of an unsigned APK.
func zipAPK(files []apkFile) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate,
			CRC32: crc32.ChecksumIEEE(f.data), UncompressedSize64: uint64(len(f.data))}
		body := f.data
		if f.align > 0 {
			h.Method = zip.Store
			if err := w.Flush(); err != nil {
				return nil, err
			}
			// The data follows a 30-byte local header, the name and the extra
			// field; pad the extra field with one record (id, size, zeros).
			start := buf.Len() + 30 + len(f.name)
			pad := (f.align - start%f.align) % f.align
			if pad > 0 && pad < 4 {
				pad += f.align
			}
			if pad > 0 {
				h.Extra = make([]byte, pad)
				binary.LittleEndian.PutUint16(h.Extra, 0xd935)
				binary.LittleEndian.PutUint16(h.Extra[2:], uint16(pad-4))
			}
		} else {
			var c bytes.Buffer
			z, err := flate.NewWriter(&c, flate.BestCompression)
			if err != nil {
				return nil, err
			}
			if _, err := z.Write(f.data); err != nil {
				return nil, err
			}
			if err := z.Close(); err != nil {
				return nil, err
			}
			body = c.Bytes()
		}
		h.CompressedSize64 = uint64(len(body))
		out, err := w.CreateRaw(h)
		if err != nil {
			return nil, err
		}
		if _, err := out.Write(body); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type signingKey struct {
	key  *rsa.PrivateKey
	cert []byte // DER
}

// loadSigningKey reads a PEM file holding a PKCS #8 RSA key and its
// certificate, making a self-signed debug one if the file does not exist: a
// device only installs an update signed with the key of what it replaces, so
// the key is kept.
func loadSigningKey(path string) (*signingKey, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return newSigningKey(path)
	}
	if err != nil {
		return nil, err
	}
	k := &signingKey{}
	for {
		b, rest := pem.Decode(data)
		if b == nil {
			break
		}
		data = rest
		switch b.Type {
		case "PRIVATE KEY":
			key, err := x509.ParsePKCS8PrivateKey(b.Bytes)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			r, ok := key.(*rsa.PrivateKey)
			if !ok {
				return nil, fmt.Errorf("%s: the key is not an RSA key", path)
			}
			k.key = r
		case "CERTIFICATE":
			k.cert = b.Bytes
		}
	}
	if k.key == nil || k.cert == nil {
		return nil, fmt.Errorf("%s: needs a PRIVATE KEY and a CERTIFICATE block", path)
	}
	return k, nil
}

func newSigningKey(path string) (*signingKey, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "OneApp Debug"},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0),
	}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	out := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return nil, err
	}
	return &signingKey{key, cert}, nil
}

// lengthPrefixed joins parts behind the length of all of them.
func lengthPrefixed(parts ...[]byte) []byte {
	out := make([]byte, 4)
	for _, p := range parts {
		out = append(out, p...)
	}
	binary.LittleEndian.PutUint32(out, uint32(len(out)-4))
	return out
}

// sign adds an APK Signature Scheme v2 block to a zip file without a comment
// (source.android.com/docs/security/features/apksigning/v2).
func sign(apk []byte, k *signingKey) ([]byte, error) {
	const eocdSize = 22
	le := binary.LittleEndian
	if len(apk) < eocdSize || le.Uint32(apk[len(apk)-eocdSize:]) != 0x06054b50 {
		return nil, errors.New("no end of central directory record")
	}
	eocd := apk[len(apk)-eocdSize:]
	cd := int(le.Uint32(eocd[16:]))
	if cd > len(apk)-eocdSize {
		return nil, errors.New("bad central directory offset")
	}

	// The digest of 1 MB chunks of the entries, the directory and the end
	// record; the record still points where the signing block will start.
	var digests []byte
	var count uint32
	for _, part := range [][]byte{apk[:cd], apk[cd : len(apk)-eocdSize], eocd} {
		for len(part) > 0 {
			c := part[:min(len(part), 1<<20)]
			part = part[len(c):]
			h := sha256.New()
			h.Write(le.AppendUint32([]byte{0xa5}, uint32(len(c))))
			h.Write(c)
			digests = h.Sum(digests)
			count++
		}
	}
	top := sha256.Sum256(append(le.AppendUint32([]byte{0x5a}, count), digests...))

	const rsaPKCS1SHA256 = 0x0103
	alg := le.AppendUint32(nil, rsaPKCS1SHA256)
	signed := append(lengthPrefixed(lengthPrefixed(alg, lengthPrefixed(top[:]))), lengthPrefixed(lengthPrefixed(k.cert))...)
	signed = append(signed, lengthPrefixed()...) // no additional attributes
	sum := sha256.Sum256(signed)
	signature, err := rsa.SignPKCS1v15(nil, k.key, crypto.SHA256, sum[:])
	if err != nil {
		return nil, err
	}
	public, err := x509.MarshalPKIXPublicKey(&k.key.PublicKey)
	if err != nil {
		return nil, err
	}
	signer := lengthPrefixed(lengthPrefixed(signed),
		lengthPrefixed(lengthPrefixed(alg, lengthPrefixed(signature))),
		lengthPrefixed(public))
	v2 := lengthPrefixed(signer)

	const v2ID = 0x7109871a
	pair := le.AppendUint64(nil, uint64(4+len(v2)))
	pair = append(le.AppendUint32(pair, v2ID), v2...)
	size := uint64(len(pair) + 8 + 16)
	block := append(le.AppendUint64(nil, size), pair...)
	block = append(le.AppendUint64(block, size), "APK Sig Block 42"...)

	out := append(append(append([]byte{}, apk[:cd]...), block...), apk[cd:]...)
	le.PutUint32(out[len(out)-eocdSize+16:], uint32(cd+len(block)))
	return out, nil
}
