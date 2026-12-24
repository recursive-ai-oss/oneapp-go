package pack

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Signing with a certificate in the Windows certificate store, and with a cloud
// signing service. The store's private keys are often not exportable, so the
// package digest is signed by the key where it lives: Windows PowerShell
// (.NET's CNG wrappers) signs a hash with it, and the signature comes back.
// Both ways run on Windows only; planSigning has already refused other systems.

// prepareWindowsSigning finds the certificate (store) or the tools (cloud).
func (plan *signingPlan) prepareWindowsSigning(ctx context.Context, p *Project) error {
	if plan.kind == signCloud {
		return plan.findCloudTools()
	}
	script := `$ErrorActionPreference = 'Stop'
$c = Get-ChildItem Cert:\CurrentUser\My, Cert:\LocalMachine\My | Where-Object { $_.Thumbprint -eq ` + psQuote(plan.thumbprint) + ` } | Select-Object -First 1
if (-not $c) { exit 3 }
if (-not $c.HasPrivateKey) { exit 4 }
$ch = New-Object System.Security.Cryptography.X509Certificates.X509Chain
$ch.ChainPolicy.RevocationMode = 'NoCheck'
[void]$ch.Build($c)
'STORE=' + $(if ($c.PSParentPath -like '*LocalMachine*') { 'LocalMachine' } else { 'CurrentUser' })
foreach ($e in $ch.ChainElements) { [Convert]::ToBase64String($e.Certificate.RawData) }
`
	stdout, stderr, code, err := powerShell(ctx, script)
	if err != nil {
		return &Error{Code: "powershell_missing", Message: "Windows PowerShell could not be started: " + err.Error()}
	}
	switch code {
	case 0:
	case 3:
		return &Error{Code: "cert_not_found", Message: "no certificate with thumbprint " + plan.thumbprint + " is in the current user's or the computer's Personal store; import it, or sign with --cert FILE.pfx", Usage: true}
	case 4:
		return &Error{Code: "cert_no_key", Message: "the certificate " + plan.thumbprint + " in the store has no private key on this machine", Usage: true}
	default:
		return &Error{Code: "cert_store_failed", Message: "reading the certificate store failed: " + clip(stderr, 800)}
	}
	var chain []*x509.Certificate
	store := "CurrentUser"
	for _, line := range strings.Split(strings.ReplaceAll(stdout, "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(line, "STORE="); ok {
			store = v
			continue
		}
		if line == "" {
			continue
		}
		der, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			continue
		}
		if c, err := x509.ParseCertificate(der); err == nil {
			chain = append(chain, c)
		}
	}
	if len(chain) == 0 {
		return &Error{Code: "cert_store_failed", Message: "the store gave no certificate for " + plan.thumbprint}
	}
	leaf := chain[0]
	now := time.Now()
	if now.After(leaf.NotAfter) {
		return &Error{Code: "cert_expired", Message: "the certificate " + plan.thumbprint + " expired on " + leaf.NotAfter.UTC().Format("2006-01-02"), Usage: true}
	}
	if !canSignCode(leaf) {
		return &Error{Code: "cert_not_code_signing", Message: "the certificate " + plan.thumbprint + " is not for code signing", Usage: true}
	}
	subject := subjectString(leaf)
	if plan.publisher != "" && !sameDN(plan.publisher, subject) {
		return &Error{Code: "publisher_mismatch", Message: "the publisher " + plan.publisher + " is not the certificate's subject " + subject + "; use --publisher \"" + subject + "\" or leave the flag out", Usage: true}
	}
	plan.publisher, plan.cert, plan.chain = subject, leaf, chain
	plan.signer = &storeSigner{thumbprint: plan.thumbprint, store: store, pub: leaf.PublicKey}
	return nil
}

// storeSigner signs a digest with a store certificate's private key.
type storeSigner struct {
	thumbprint, store string
	pub               crypto.PublicKey
}

func (s *storeSigner) Public() crypto.PublicKey { return s.pub }

func (s *storeSigner) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if opts == nil || opts.HashFunc() != crypto.SHA256 {
		return nil, &Error{Code: "sign_failed", Message: "the store signer signs SHA-256 digests only"}
	}
	var get, call string
	switch s.pub.(type) {
	case *rsa.PublicKey:
		get = `[System.Security.Cryptography.X509Certificates.RSACertificateExtensions]::GetRSAPrivateKey($c)`
		call = `$k.SignHash($h, [System.Security.Cryptography.HashAlgorithmName]::SHA256, [System.Security.Cryptography.RSASignaturePadding]::Pkcs1)`
	case *ecdsa.PublicKey:
		get = `[System.Security.Cryptography.X509Certificates.ECDsaCertificateExtensions]::GetECDsaPrivateKey($c)`
		call = `$k.SignHash($h)`
	default:
		return nil, &Error{Code: "sign_failed", Message: "the certificate's key is neither RSA nor ECDSA"}
	}
	script := `$ErrorActionPreference = 'Stop'
$c = Get-Item ('Cert:\` + s.store + `\My\' + ` + psQuote(s.thumbprint) + `)
$k = ` + get + `
$h = [Convert]::FromBase64String(` + psQuote(base64.StdEncoding.EncodeToString(digest)) + `)
[Convert]::ToBase64String(` + call + `)
`
	stdout, stderr, code, err := powerShell(context.Background(), script)
	if err != nil || code != 0 {
		return nil, &Error{Code: "sign_failed", Message: "signing with the store certificate failed: " + clip(stderr, 800)}
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(stdout))
	if err != nil {
		return nil, &Error{Code: "sign_failed", Message: "the store's signature is not base64"}
	}
	if _, ok := s.pub.(*ecdsa.PublicKey); ok && len(sig)%2 == 0 {
		// .NET returns r and s side by side (IEEE P1363); CMS wants a DER pair.
		r, sv := new(big.Int).SetBytes(sig[:len(sig)/2]), new(big.Int).SetBytes(sig[len(sig)/2:])
		return asn1.Marshal(struct{ R, S *big.Int }{r, sv})
	}
	return sig, nil
}

// --- cloud signing ---------------------------------------------------------------

// findCloudTools locates signtool.exe and the cloud signing client library.
func (plan *signingPlan) findCloudTools() error {
	tool := os.Getenv("ONEAPP_SIGNTOOL")
	if tool == "" {
		tool = findSigntool()
	}
	if tool == "" || !fileExistsPlain(tool) {
		return &Error{Code: "signtool_missing", Message: "signtool.exe was not found" + describeTool(tool) + "; install the Windows SDK (its signing tools), or set ONEAPP_SIGNTOOL to the file", Usage: true}
	}
	dlib := os.Getenv("ONEAPP_CLOUD_SIGN_DLIB")
	if dlib == "" {
		dlib = findCloudDlib()
	}
	if dlib == "" || !fileExistsPlain(dlib) {
		return &Error{Code: "cloud_dlib_missing", Message: "Azure.CodeSigning.Dlib.dll (Microsoft's signing client) was not found" + describeTool(dlib) + "; install the Artifact Signing client tools, or set ONEAPP_CLOUD_SIGN_DLIB to the file", Usage: true}
	}
	plan.signtool, plan.dlib = tool, dlib
	return nil
}

func describeTool(p string) string {
	if p == "" {
		return ""
	}
	return " at " + p
}

// findSigntool looks in the Windows SDK folders, the newest SDK first.
func findSigntool() string {
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if root == "" {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(root, "Windows Kits", "10", "bin", "*", "x64", "signtool.exe"))
		sort.Strings(matches)
		if len(matches) > 0 {
			return matches[len(matches)-1]
		}
	}
	return ""
}

func findCloudDlib() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	for _, name := range []string{"MicrosoftArtifactSigningClientTools", "MicrosoftTrustedSigningClientTools"} {
		p := filepath.Join(local, "Microsoft", name, "Azure.CodeSigning.Dlib.dll")
		if fileExistsPlain(p) {
			return p
		}
	}
	return ""
}

// signFile signs a finished package with signtool and the cloud service.
func (plan *signingPlan) signFile(ctx context.Context, path string) error {
	if plan.kind != signCloud {
		return nil
	}
	meta, err := os.CreateTemp("", "oneapp-sign-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(meta.Name())
	doc, _ := json.Marshal(map[string]string{"Endpoint": plan.cloud.endpoint, "CodeSigningAccountName": plan.cloud.account, "CertificateProfileName": plan.cloud.profile})
	meta.Write(doc)
	meta.Close()
	stamp := plan.timestampURL
	if stamp == "" {
		stamp = "http://timestamp.acs.microsoft.com"
	}
	out, err := runTool(ctx, plan.signtool, "sign", "/fd", "SHA256", "/tr", stamp, "/td", "SHA256", "/dlib", plan.dlib, "/dmdf", meta.Name(), path)
	if err != nil {
		return &Error{Code: "cloud_sign_failed", Message: "signtool failed: " + clip(out, 1500)}
	}
	return nil
}
