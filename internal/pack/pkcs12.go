package pack

import (
	"bytes"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"unicode/utf16"
)

// A PKCS #12 (RFC 7292) reader, enough to open the files people sign with: a
// certificate chain and one private key, protected by a password. It reads
// the encryption schemes OpenSSL 3, Windows and older tools write: PBES2
// (PBKDF2 with AES or 3DES), and the original PKCS #12 schemes with 3DES or
// RC2-40. The file is untrusted input: every length and count is bounded.

const (
	maxPFXSize        = 4 << 20
	maxPFXIterations  = 20_000_000
	maxPFXSaltSize    = 1024
	maxPFXBagCount    = 256
	maxPFXContentSize = maxPFXSize
)

var (
	oidData            = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidEncryptedData   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 6}
	oidKeyBag          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 1}
	oidShroudedKeyBag  = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 2}
	oidCertBag         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 10, 1, 3}
	oidX509Certificate = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 22, 1}
	oidPBES2           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 13}
	oidPBKDF2          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 5, 12}
	oidPBE3DES         = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 1, 3}
	oidPBE2Key3DES     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 1, 4}
	oidPBERC2_128      = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 1, 5}
	oidPBERC2_40       = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 12, 1, 6}
	oidAES128CBC       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 2}
	oidAES192CBC       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 22}
	oidAES256CBC       = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 1, 42}
	oidDESEDE3CBC      = asn1.ObjectIdentifier{1, 2, 840, 113549, 3, 7}
	oidHMACSHA1        = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 7}
	oidHMACSHA224      = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 8}
	oidHMACSHA256      = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 9}
	oidHMACSHA384      = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 10}
	oidHMACSHA512      = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 11}
	oidSHA1            = asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}
	oidSHA256          = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA384          = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	oidSHA512          = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 3}
)

// Errors a PFX read reports; the signing code maps them to its own codes.
var (
	errPFXPassword = errors.New("the password does not open the certificate file")
	errPFXFormat   = errors.New("not a PKCS #12 file")
)

type pfxFile struct {
	Version  int
	AuthSafe pfxContentInfo
	MacData  pfxMacData `asn1:"optional"`
}

type pfxContentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"tag:0,explicit,optional"`
}

type pfxMacData struct {
	Mac        pfxDigestInfo
	MacSalt    []byte
	Iterations int `asn1:"optional,default:1"`
}

type pfxDigestInfo struct {
	Algorithm pfxAlgID
	Digest    []byte
}

type pfxAlgID struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type pfxEncryptedData struct {
	Version int
	Content struct {
		Type      asn1.ObjectIdentifier
		Algorithm pfxAlgID
		Encrypted asn1.RawValue `asn1:"tag:0,optional"`
	}
}

type pfxSafeBag struct {
	ID    asn1.ObjectIdentifier
	Value asn1.RawValue `asn1:"tag:0,explicit"`
	Attrs asn1.RawValue `asn1:"set,optional"`
}

type pfxCertBag struct {
	ID   asn1.ObjectIdentifier
	Cert asn1.RawValue `asn1:"tag:0,explicit"`
}

type pfxEncryptedKey struct {
	Algorithm pfxAlgID
	Data      []byte
}

// ParsePFX opens a PKCS #12 file. It returns the certificates (the signer's
// first when the file says which, otherwise in file order) and the private
// key, nil when the file has none (errPFXNoKey is then not returned: the
// caller decides, since a certificate-only file is valid input for others).
func ParsePFX(data []byte, password string) (certs []*x509.Certificate, key crypto.PrivateKey, err error) {
	if len(data) > maxPFXSize {
		return nil, nil, fmt.Errorf("%w: larger than %d MiB", errPFXFormat, maxPFXSize>>20)
	}
	var p pfxFile
	rest, err := asn1.Unmarshal(data, &p)
	if err != nil || len(rest) != 0 || p.Version != 3 || !p.AuthSafe.Type.Equal(oidData) {
		return nil, nil, errPFXFormat
	}
	var authSafe []byte
	if _, err := asn1.Unmarshal(p.AuthSafe.Content.Bytes, &authSafe); err != nil {
		return nil, nil, errPFXFormat
	}
	// Which password spelling opens it: the empty password is written as no
	// bytes by some tools and as a lone terminator by others (RFC 7292 B.1).
	passwords := [][]byte{bmpPassword(password)}
	if password == "" {
		passwords = append(passwords, nil)
	}
	var good []byte
	if p.MacData.Mac.Algorithm.Algorithm != nil {
		ok := false
		for _, pw := range passwords {
			if verifyPFXMac(p.MacData, authSafe, pw) {
				good, ok = pw, true
				break
			}
		}
		if !ok {
			return nil, nil, errPFXPassword
		}
	} else {
		good = passwords[0]
	}
	var contents []pfxContentInfo
	if rest, err := asn1.Unmarshal(authSafe, &contents); err != nil || len(rest) != 0 || len(contents) > maxPFXBagCount {
		return nil, nil, errPFXFormat
	}
	for _, ci := range contents {
		var safe []byte
		switch {
		case ci.Type.Equal(oidData):
			if _, err := asn1.Unmarshal(ci.Content.Bytes, &safe); err != nil {
				return nil, nil, errPFXFormat
			}
		case ci.Type.Equal(oidEncryptedData):
			var ed pfxEncryptedData
			if _, err := asn1.Unmarshal(ci.Content.Bytes, &ed); err != nil {
				return nil, nil, errPFXFormat
			}
			plain, err := decryptPBE(ed.Content.Algorithm, ed.Content.Encrypted.Bytes, password, good)
			if err != nil {
				return nil, nil, err
			}
			safe = plain
		default:
			continue
		}
		var bags []pfxSafeBag
		if rest, err := asn1.Unmarshal(safe, &bags); err != nil || len(rest) != 0 || len(bags) > maxPFXBagCount {
			return nil, nil, errPFXFormat
		}
		for _, b := range bags {
			switch {
			case b.ID.Equal(oidCertBag):
				var cb pfxCertBag
				if _, err := asn1.Unmarshal(b.Value.Bytes, &cb); err != nil || !cb.ID.Equal(oidX509Certificate) {
					continue
				}
				var der []byte
				if _, err := asn1.Unmarshal(cb.Cert.Bytes, &der); err != nil {
					continue
				}
				c, err := x509.ParseCertificate(der)
				if err != nil {
					continue
				}
				certs = append(certs, c)
			case b.ID.Equal(oidKeyBag), b.ID.Equal(oidShroudedKeyBag):
				if key != nil {
					continue
				}
				der := b.Value.Bytes
				if b.ID.Equal(oidShroudedKeyBag) {
					var ek pfxEncryptedKey
					if _, err := asn1.Unmarshal(b.Value.Bytes, &ek); err != nil {
						return nil, nil, errPFXFormat
					}
					plain, err := decryptPBE(ek.Algorithm, ek.Data, password, good)
					if err != nil {
						return nil, nil, err
					}
					der = plain
				}
				k, err := x509.ParsePKCS8PrivateKey(der)
				if err != nil {
					return nil, nil, fmt.Errorf("%w: the private key is not PKCS #8: %v", errPFXFormat, err)
				}
				key = k
			}
		}
	}
	return certs, key, nil
}

// bmpPassword is the PKCS #12 password form: UTF-16 big endian with a
// terminating zero character (RFC 7292 appendix B.1).
func bmpPassword(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, 2*len(u)+2)
	for _, c := range u {
		out = append(out, byte(c>>8), byte(c))
	}
	return append(out, 0, 0)
}

func hashFor(oid asn1.ObjectIdentifier) func() hash.Hash {
	switch {
	case oid.Equal(oidSHA1), oid.Equal(oidHMACSHA1):
		return sha1.New
	case oid.Equal(oidSHA256), oid.Equal(oidHMACSHA256):
		return sha256.New
	case oid.Equal(oidHMACSHA224):
		return sha256.New224
	case oid.Equal(oidSHA384), oid.Equal(oidHMACSHA384):
		return sha512.New384
	case oid.Equal(oidSHA512), oid.Equal(oidHMACSHA512):
		return sha512.New
	}
	return nil
}

func verifyPFXMac(m pfxMacData, content, password []byte) bool {
	h := hashFor(m.Mac.Algorithm.Algorithm)
	if h == nil || m.Iterations < 1 || m.Iterations > maxPFXIterations || len(m.MacSalt) > maxPFXSaltSize {
		return false
	}
	key := pkcs12KDF(h, m.MacSalt, password, 3, m.Iterations, h().Size())
	mac := hmac.New(h, key)
	mac.Write(content)
	return subtle.ConstantTimeCompare(mac.Sum(nil), m.Mac.Digest) == 1
}

// pkcs12KDF is the key derivation of RFC 7292 appendix B.2; id selects the
// purpose (1 key, 2 IV, 3 MAC key).
func pkcs12KDF(newHash func() hash.Hash, salt, password []byte, id byte, iterations, size int) []byte {
	v := newHash().BlockSize()
	repeat := func(b []byte) []byte {
		if len(b) == 0 {
			return nil
		}
		n := v * ((len(b) + v - 1) / v)
		out := make([]byte, n)
		for i := range out {
			out[i] = b[i%len(b)]
		}
		return out
	}
	d := bytes.Repeat([]byte{id}, v)
	in := append(repeat(salt), repeat(password)...)
	var out []byte
	for len(out) < size {
		h := newHash()
		h.Write(d)
		h.Write(in)
		a := h.Sum(nil)
		for i := 1; i < iterations; i++ {
			h = newHash()
			h.Write(a)
			a = h.Sum(nil)
		}
		out = append(out, a...)
		if len(out) >= size {
			break
		}
		b := repeat(a)[:v]
		bb := new(big.Int).SetBytes(b)
		bb.Add(bb, big.NewInt(1))
		for j := 0; j < len(in)/v; j++ {
			blk := new(big.Int).SetBytes(in[j*v : (j+1)*v])
			blk.Add(blk, bb)
			bs := blk.Bytes()
			if len(bs) > v {
				bs = bs[len(bs)-v:] // modulo 2^(8v)
			}
			copy(in[j*v:], make([]byte, v))
			copy(in[j*v+v-len(bs):], bs)
		}
	}
	return out[:size]
}

type pbeParams struct {
	Salt       []byte
	Iterations int
}

type pbes2Params struct {
	KDF    pfxAlgID
	Scheme pfxAlgID
}

type pbkdf2Params struct {
	Salt       asn1.RawValue
	Iterations int
	KeyLength  int      `asn1:"optional"`
	PRF        pfxAlgID `asn1:"optional"`
}

// decryptPBE opens data protected by the password-based scheme alg names.
// bmp is the PKCS #12 form of the password, plain the text for PBES2.
func decryptPBE(alg pfxAlgID, data []byte, plain string, bmp []byte) ([]byte, error) {
	if len(data) > maxPFXContentSize {
		return nil, errPFXFormat
	}
	switch {
	case alg.Algorithm.Equal(oidPBES2):
		var pp pbes2Params
		if _, err := asn1.Unmarshal(alg.Parameters.FullBytes, &pp); err != nil || !pp.KDF.Algorithm.Equal(oidPBKDF2) {
			return nil, fmt.Errorf("%w: unsupported key derivation", errPFXFormat)
		}
		var kp pbkdf2Params
		if _, err := asn1.Unmarshal(pp.KDF.Parameters.FullBytes, &kp); err != nil || kp.Salt.Tag != asn1.TagOctetString {
			return nil, errPFXFormat
		}
		if kp.Iterations < 1 || kp.Iterations > maxPFXIterations || len(kp.Salt.Bytes) > maxPFXSaltSize {
			return nil, fmt.Errorf("%w: key derivation limits", errPFXFormat)
		}
		prf := sha1.New
		if kp.PRF.Algorithm != nil {
			if prf = hashFor(kp.PRF.Algorithm); prf == nil {
				return nil, fmt.Errorf("%w: unsupported PBKDF2 hash", errPFXFormat)
			}
		}
		var keyLen int
		var newBlock func([]byte) (cipher.Block, error)
		switch {
		case pp.Scheme.Algorithm.Equal(oidAES128CBC):
			keyLen, newBlock = 16, aes.NewCipher
		case pp.Scheme.Algorithm.Equal(oidAES192CBC):
			keyLen, newBlock = 24, aes.NewCipher
		case pp.Scheme.Algorithm.Equal(oidAES256CBC):
			keyLen, newBlock = 32, aes.NewCipher
		case pp.Scheme.Algorithm.Equal(oidDESEDE3CBC):
			keyLen, newBlock = 24, des.NewTripleDESCipher
		default:
			return nil, fmt.Errorf("%w: unsupported cipher", errPFXFormat)
		}
		var iv []byte
		if _, err := asn1.Unmarshal(pp.Scheme.Parameters.FullBytes, &iv); err != nil {
			return nil, errPFXFormat
		}
		key, err := pbkdf2.Key(prf, plain, kp.Salt.Bytes, kp.Iterations, keyLen)
		if err != nil {
			return nil, errPFXFormat
		}
		blk, err := newBlock(key)
		if err != nil || len(iv) != blk.BlockSize() {
			return nil, errPFXFormat
		}
		return cbcDecrypt(blk, iv, data)
	case alg.Algorithm.Equal(oidPBE3DES), alg.Algorithm.Equal(oidPBERC2_40), alg.Algorithm.Equal(oidPBE2Key3DES), alg.Algorithm.Equal(oidPBERC2_128):
		var pp pbeParams
		if _, err := asn1.Unmarshal(alg.Parameters.FullBytes, &pp); err != nil {
			return nil, errPFXFormat
		}
		if pp.Iterations < 1 || pp.Iterations > maxPFXIterations || len(pp.Salt) > maxPFXSaltSize {
			return nil, fmt.Errorf("%w: key derivation limits", errPFXFormat)
		}
		var keyLen, bits int
		var rc2 bool
		switch {
		case alg.Algorithm.Equal(oidPBE3DES):
			keyLen = 24
		case alg.Algorithm.Equal(oidPBE2Key3DES):
			keyLen = 16
		case alg.Algorithm.Equal(oidPBERC2_40):
			keyLen, bits, rc2 = 5, 40, true
		default:
			keyLen, bits, rc2 = 16, 128, true
		}
		key := pkcs12KDF(sha1.New, pp.Salt, bmp, 1, pp.Iterations, keyLen)
		iv := pkcs12KDF(sha1.New, pp.Salt, bmp, 2, pp.Iterations, 8)
		var blk cipher.Block
		var err error
		switch {
		case rc2:
			blk, err = newRC2(key, bits)
		case keyLen == 16:
			blk, err = des.NewTripleDESCipher(append(append([]byte{}, key...), key[:8]...))
		default:
			blk, err = des.NewTripleDESCipher(key)
		}
		if err != nil {
			return nil, errPFXFormat
		}
		return cbcDecrypt(blk, iv, data)
	}
	return nil, fmt.Errorf("%w: unsupported encryption scheme %v", errPFXFormat, alg.Algorithm)
}

// cbcDecrypt decrypts and strips PKCS #7 padding. A padding error is how a
// wrong password shows in an encrypted part, so it is reported as one.
func cbcDecrypt(b cipher.Block, iv, data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%b.BlockSize() != 0 {
		return nil, errPFXFormat
	}
	out := make([]byte, len(data))
	cipher.NewCBCDecrypter(b, iv).CryptBlocks(out, data)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > b.BlockSize() || pad > len(out) {
		return nil, errPFXPassword
	}
	for _, c := range out[len(out)-pad:] {
		if int(c) != pad {
			return nil, errPFXPassword
		}
	}
	return out[:len(out)-pad], nil
}
