package pack

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/asn1"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"time"
)

// An RFC 3161 time-stamp client: a signature's SHA-256 is sent to a time
// stamping authority and the token it returns is embedded in the signature, so
// the signature stays valid after the certificate expires.

const (
	maxTimestampResponse = 1 << 20
	timestampTimeout     = 30 * time.Second
)

var oidTSTInfo = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}

// timestampToken asks the service at rawURL for a token over the imprint and
// returns it (a CMS ContentInfo), checked against the imprint and the nonce.
func timestampToken(ctx context.Context, rawURL string, imprint [32]byte) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%s is not an http or https address", rawURL)
	}
	nonceBytes := make([]byte, 8)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	nonceBytes[0] &= 0x7f // a positive number
	nonce := new(big.Int).SetBytes(nonceBytes)
	// TimeStampReq (RFC 3161 2.4.1): version 1, the imprint, the nonce, and
	// certReq so the token carries the authority's certificate.
	req := derSeq(derInt(1), derSeq(derSHA256Alg(), derOctets(imprint[:])), derBigInt(nonce), []byte{0x01, 0x01, 0xff})
	ctx, cancel := context.WithTimeout(ctx, timestampTimeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(req))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/timestamp-query")
	resp, err := http.DefaultClient.Do(hr)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", rawURL, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTimestampResponse+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxTimestampResponse {
		return nil, fmt.Errorf("the answer is larger than %d MiB", maxTimestampResponse>>20)
	}
	var tr struct {
		Status struct {
			Status int
			Rest   asn1.RawValue  `asn1:"optional"`
			Fail   asn1.BitString `asn1:"optional"`
		}
		Token asn1.RawValue `asn1:"optional"`
	}
	if rest, err := asn1.Unmarshal(body, &tr); err != nil || len(rest) != 0 {
		return nil, fmt.Errorf("the answer is not a time-stamp response")
	}
	if tr.Status.Status > 1 { // granted, grantedWithMods
		return nil, fmt.Errorf("the service refused (status %d)", tr.Status.Status)
	}
	if len(tr.Token.FullBytes) == 0 {
		return nil, fmt.Errorf("the response holds no token")
	}
	if err := checkToken(tr.Token.FullBytes, imprint, nonce); err != nil {
		return nil, err
	}
	return tr.Token.FullBytes, nil
}

// checkToken reads the TSTInfo inside the token and compares its imprint and
// nonce with what was asked (RFC 3161 2.4.2).
func checkToken(token []byte, imprint [32]byte, nonce *big.Int) error {
	var ci struct {
		Type    asn1.ObjectIdentifier
		Content asn1.RawValue `asn1:"tag:0,explicit"`
	}
	if _, err := asn1.Unmarshal(token, &ci); err != nil || !ci.Type.Equal(oidSignedData) {
		return fmt.Errorf("the token is not a signed-data structure")
	}
	var sd struct {
		Version int
		Digests asn1.RawValue
		Content struct {
			Type    asn1.ObjectIdentifier
			Content asn1.RawValue `asn1:"tag:0,explicit"`
		}
	}
	if _, err := asn1.Unmarshal(ci.Content.Bytes, &sd); err != nil || !sd.Content.Type.Equal(oidTSTInfo) {
		return fmt.Errorf("the token holds no time-stamp information")
	}
	var info []byte
	if _, err := asn1.Unmarshal(sd.Content.Content.Bytes, &info); err != nil {
		return fmt.Errorf("the token's content is malformed")
	}
	// TSTInfo ::= SEQUENCE { version, policy, messageImprint, serialNumber, genTime,
	// accuracy OPTIONAL, ordering OPTIONAL, nonce OPTIONAL, ... }: walk the elements.
	var seq asn1.RawValue
	if _, err := asn1.Unmarshal(info, &seq); err != nil || seq.Tag != asn1.TagSequence {
		return fmt.Errorf("the token's time-stamp information is malformed")
	}
	var fields []asn1.RawValue
	for data := seq.Bytes; len(data) > 0 && len(fields) < 32; {
		var f asn1.RawValue
		r, err := asn1.Unmarshal(data, &f)
		if err != nil {
			return fmt.Errorf("the token's time-stamp information is malformed")
		}
		fields, data = append(fields, f), r
	}
	if len(fields) < 5 {
		return fmt.Errorf("the token's time-stamp information is incomplete")
	}
	var mi struct {
		Alg  asn1.RawValue
		Hash []byte
	}
	if _, err := asn1.Unmarshal(fields[2].FullBytes, &mi); err != nil || !bytes.Equal(mi.Hash, imprint[:]) {
		return fmt.Errorf("the token is for a different digest")
	}
	for _, f := range fields[5:] {
		if f.Class == asn1.ClassUniversal && f.Tag == asn1.TagInteger && new(big.Int).SetBytes(f.Bytes).Cmp(nonce) == 0 {
			return nil
		}
	}
	return fmt.Errorf("the token does not carry the request's nonce")
}
