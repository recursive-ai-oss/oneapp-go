package pack

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"math/big"
	"sort"
)

// The signature of an MSIX package: AppxSignature.p7x is the magic "PKCX"
// followed by a PKCS #7 / CMS SignedData (RFC 5652) in the Authenticode form
// (Microsoft's Authenticode PE signature format, which names the content type
// SPC_INDIRECT_DATA). The signed content carries the package's digests: the
// SHA-256 of the file data, of the central directory, of [Content_Types].xml
// and of AppxBlockMap.xml.

var (
	oidSignedData     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidSpcIndirect    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 4}
	oidSpcSipInfo     = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 30}
	oidSpcOpusInfo    = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 12}
	oidSpcStatement   = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 11}
	oidSpcIndividual  = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 2, 1, 21}
	oidAttrContent    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidAttrDigest     = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidRSA            = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidECDSASHA256    = asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}
	oidTimestampToken = asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 311, 3, 3, 1} // RFC 3161 token as an unsigned attribute
)

// appxSIP is the GUID of the package signature format (0AC5DF4B-CE07-4DE2-B76E-23C839A09FD1)
// in the byte order Windows stores a GUID: the first three fields little endian.
var appxSIP = []byte{0x4b, 0xdf, 0xc5, 0x0a, 0x07, 0xce, 0xe2, 0x4d, 0xb7, 0x6e, 0x23, 0xc8, 0x39, 0xa0, 0x9f, 0xd1}

// --- DER building blocks (X.690) ------------------------------------------

func derLen(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var b []byte
	for v := n; v > 0; v >>= 8 {
		b = append([]byte{byte(v)}, b...)
	}
	return append([]byte{0x80 | byte(len(b))}, b...)
}

func derTLV(tag byte, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	return append(append([]byte{tag}, derLen(len(body))...), body...)
}

func derSeq(parts ...[]byte) []byte { return derTLV(0x30, parts...) }

// derSet sorts its members, as DER requires of a SET OF (X.690 11.6).
func derSet(parts ...[]byte) []byte {
	p := append([][]byte(nil), parts...)
	sort.Slice(p, func(i, j int) bool { return bytes.Compare(p[i], p[j]) < 0 })
	return derTLV(0x31, p...)
}

func derOID(o asn1.ObjectIdentifier) []byte {
	b, _ := asn1.Marshal(o)
	return b
}

func derOctets(b []byte) []byte { return derTLV(0x04, b) }
func derInt(n int64) []byte     { b, _ := asn1.Marshal(n); return b }
func derBigInt(n *big.Int) []byte {
	b, _ := asn1.Marshal(n)
	return b
}

var derNull = []byte{0x05, 0x00}

func derSHA256Alg() []byte { return derSeq(derOID(oidSHA256), derNull) }

// --- package digests ---------------------------------------------------------

// AppxDigests are the four hashes a package signature covers.
type AppxDigests struct {
	// Files is the SHA-256 of the zip file up to its central directory
	// (the entries other than the signature), Directory of the central
	// directory without the signature's record, ContentTypes and BlockMap
	// of the two files' bytes.
	Files, Directory, ContentTypes, BlockMap [32]byte
}

// blob is the signed content: "APPX" and the four hashes, each with a tag.
func (d AppxDigests) blob() []byte {
	var b []byte
	b = append(b, "APPX"...)
	for _, e := range []struct {
		tag string
		h   [32]byte
	}{{"AXPC", d.Files}, {"AXCD", d.Directory}, {"AXCT", d.ContentTypes}, {"AXBM", d.BlockMap}} {
		b = append(b, e.tag...)
		b = append(b, e.h[:]...)
	}
	return b
}

// SignAppx returns the contents of AppxSignature.p7x: the signature over the
// digests by the certificate's key. timestamp, when it is not nil, is called
// with the SHA-256 of the signature and returns an RFC 3161 token to embed.
func SignAppx(d AppxDigests, chain []*x509.Certificate, key crypto.Signer, timestamp func(imprint [32]byte) ([]byte, error)) ([]byte, error) {
	if len(chain) == 0 {
		return nil, errors.New("no certificate to sign with")
	}
	leaf := chain[0]
	// SpcIndirectDataContent: what is signed. Its digest field holds the
	// package's digest blob.
	sip := derSeq(derInt(0x01010000), derOctets(appxSIP), derInt(0), derInt(0), derInt(0), derInt(0), derInt(0))
	indirect := derSeq(
		derSeq(derOID(oidSpcSipInfo), sip),
		derSeq(derSHA256Alg(), derOctets(d.blob())),
	)
	// The CMS message digest is over the content octets of the SEQUENCE,
	// without its tag and length (RFC 5652 5.4; Authenticode does the same).
	_, hdr := splitDER(indirect)
	contentHash := sha256.Sum256(indirect[hdr:])

	attrs := [][]byte{
		derSeq(derOID(oidAttrContent), derSet(derOID(oidSpcIndirect))),
		derSeq(derOID(oidSpcOpusInfo), derSet(derSeq())),
		derSeq(derOID(oidSpcStatement), derSet(derSeq(derOID(oidSpcIndividual)))),
		derSeq(derOID(oidAttrDigest), derSet(derOctets(contentHash[:]))),
	}
	// The signature is over the attributes as a SET OF (RFC 5652 5.4); the
	// SignerInfo carries them with the implicit [0] tag.
	set := derSet(attrs...)
	toSign := sha256.Sum256(set)
	sig, err := key.Sign(rand.Reader, toSign[:], crypto.SHA256)
	if err != nil {
		return nil, err
	}
	var sigAlg []byte
	switch key.Public().(type) {
	case *rsa.PublicKey:
		sigAlg = derSeq(derOID(oidRSA), derNull)
	case *ecdsa.PublicKey:
		sigAlg = derSeq(derOID(oidECDSASHA256))
	default:
		return nil, errors.New("the key is neither RSA nor ECDSA")
	}
	signerInfo := [][]byte{
		derInt(1),
		derSeq(leaf.RawIssuer, derBigInt(leaf.SerialNumber)),
		derSHA256Alg(),
		append([]byte{0xA0}, set[1:]...), // [0] IMPLICIT: the SET's tag replaced
		sigAlg,
		derOctets(sig),
	}
	if timestamp != nil {
		token, err := timestamp(sha256.Sum256(sig))
		if err != nil {
			return nil, err
		}
		unsigned := derSeq(derOID(oidTimestampToken), derSet(token))
		signerInfo = append(signerInfo, derTLV(0xA1, unsigned))
	}
	var certs []byte
	for _, c := range chain {
		certs = append(certs, c.Raw...)
	}
	signedData := derSeq(
		derInt(1),
		derSet(derSHA256Alg()),
		derSeq(derOID(oidSpcIndirect), derTLV(0xA0, indirect)),
		derTLV(0xA0, certs),
		derSet(derSeq(signerInfo...)),
	)
	der := derSeq(derOID(oidSignedData), derTLV(0xA0, signedData))
	return append([]byte("PKCX"), der...), nil
}

// splitDER returns the element's tag and the size of its header.
func splitDER(b []byte) (tag byte, header int) {
	if len(b) < 2 {
		return 0, 0
	}
	if b[1] < 0x80 {
		return b[0], 2
	}
	return b[0], 2 + int(b[1]&0x7f)
}
