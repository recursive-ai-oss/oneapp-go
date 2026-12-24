package pack

import (
	"crypto"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// SigningFlags are the signing settings given on the command line. Each
// setting comes from, first found wins: its flag, an environment variable,
// the project file, the per-user signing file. The password never comes from
// the project: a checked-in file must not hold a secret.
type SigningFlags struct {
	// Publisher is the package publisher, "CN=Name": the subject of the
	// certificate the package is signed with.
	Publisher string
	// Cert is a PFX file; Thumbprint a certificate in the Windows store.
	Cert, Thumbprint string
	// TimestampURL is an RFC 3161 service.
	TimestampURL string
	// CloudEndpoint, CloudAccount and CloudProfile name a cloud signing service.
	CloudEndpoint, CloudAccount, CloudProfile string
}

// signingFile is the per-user signing.json; every key is optional.
type signingFile struct {
	Certificate   string `json:"certificate"`
	Password      string `json:"password"`
	Thumbprint    string `json:"thumbprint"`
	TimestampURL  string `json:"timestampUrl"`
	CloudEndpoint string `json:"cloudEndpoint"`
	CloudAccount  string `json:"cloudAccount"`
	CloudProfile  string `json:"cloudProfile"`
	// Keys other tools of the family read (macOS signing and notarisation):
	// accepted so one file serves every platform.
	Identity    string `json:"identity"`
	NotaryKey   string `json:"notaryKey"`
	NotaryKeyID string `json:"notaryKeyId"`
	NotaryIssue string `json:"notaryIssuer"`
	// UpdateKey is the private key file for update manifests.
	UpdateKey string `json:"updateKey"`
}

// maxSigningFile bounds signing.json.
const maxSigningFile = 1 << 20

// signingFilePath is where the per-user file is: ONEAPP_SIGNING_CONFIG, else
// oneapp/signing.json in the user's configuration folder.
func signingFilePath() string {
	if v := os.Getenv("ONEAPP_SIGNING_CONFIG"); v != "" {
		return v
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "oneapp", "signing.json")
	}
	return ""
}

func readSigningFile() (signingFile, string, error) {
	var f signingFile
	path := signingFilePath()
	if path == "" {
		return f, "", nil
	}
	fh, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return f, "", nil // no file is the same as an empty one
		}
		return f, "", &Error{Code: "signing_config_invalid", Message: err.Error(), Usage: true}
	}
	defer fh.Close()
	dec := json.NewDecoder(&limitedReader{r: fh, n: maxSigningFile})
	if err := dec.Decode(&f); err != nil {
		return f, "", &Error{Code: "signing_config_invalid", Message: path + ": " + err.Error() + "; the file holds one JSON object", Usage: true}
	}
	abs, _ := filepath.Abs(path)
	return f, filepath.Dir(abs), nil
}

// signingKind says how a package is signed.
type signingKind int

const (
	signNone signingKind = iota
	signPFX
	signStore
	signCloud
)

// signingPlan is the validated signing configuration of one package build.
type signingPlan struct {
	kind         signingKind
	publisher    string // the manifest's Publisher
	cert         *x509.Certificate
	chain        []*x509.Certificate // the signer's certificates, the signer's first
	signer       crypto.Signer
	thumbprint   string
	timestampURL string
	cloud        struct{ endpoint, account, profile string }
	signtool     string // the cloud way's tools
	dlib         string
}

// setting is a value and the folder a relative path in it is relative to.
type setting struct{ value, base string }

func pick(candidates ...setting) setting {
	for _, c := range candidates {
		if c.value != "" {
			return c
		}
	}
	return setting{}
}

func (s setting) path() string {
	if s.value == "" || filepath.IsAbs(s.value) || s.base == "" {
		return s.value
	}
	return filepath.Join(s.base, s.value)
}

var thumbprintPattern = regexp.MustCompile(`^[0-9A-Fa-f]{40}$`)

// planSigning reads the settings and checks them without building anything,
// so a mistake fails at once. goos is the system the tool runs on.
func planSigning(p *Project, f SigningFlags, goos string) (*signingPlan, error) {
	file, fileDir, err := readSigningFile()
	if err != nil {
		return nil, err
	}
	env := os.Getenv
	cwd, _ := os.Getwd()
	cert := pick(setting{f.Cert, cwd}, setting{env("ONEAPP_WINDOWS_CERT"), cwd}, setting{p.Certificate, p.Dir}, setting{file.Certificate, fileDir})
	thumb := pick(setting{f.Thumbprint, ""}, setting{env("ONEAPP_WINDOWS_CERT_THUMBPRINT"), ""}, setting{p.CertificateThumbprint, ""}, setting{file.Thumbprint, ""})
	endpoint := pick(setting{f.CloudEndpoint, ""}, setting{env("ONEAPP_CLOUD_SIGN_ENDPOINT"), ""}, setting{file.CloudEndpoint, ""})
	account := pick(setting{f.CloudAccount, ""}, setting{env("ONEAPP_CLOUD_SIGN_ACCOUNT"), ""}, setting{file.CloudAccount, ""})
	profile := pick(setting{f.CloudProfile, ""}, setting{env("ONEAPP_CLOUD_SIGN_PROFILE"), ""}, setting{file.CloudProfile, ""})
	stamp := pick(setting{f.TimestampURL, ""}, setting{env("ONEAPP_TIMESTAMP_URL"), ""}, setting{p.TimestampURL, ""}, setting{file.TimestampURL, ""})
	publisher := pick(setting{f.Publisher, ""}, setting{env("ONEAPP_PUBLISHER"), ""}, setting{p.Publisher, ""}).value

	plan := &signingPlan{timestampURL: stamp.value}
	cloud := endpoint.value != "" || account.value != "" || profile.value != ""
	ways := 0
	for _, on := range []bool{cert.value != "", thumb.value != "", cloud} {
		if on {
			ways++
		}
	}
	if ways > 1 {
		return nil, &Error{Code: "cert_conflict", Message: "more than one way to sign is set (a certificate file, a store thumbprint, a cloud service); set one, and look in the flags, ONEAPP_WINDOWS_CERT*, ONEAPP_CLOUD_SIGN_*, the project file and " + describeSigningFile(), Usage: true}
	}

	switch {
	case cloud:
		var missing []string
		for _, m := range []struct{ name, v string }{{"endpoint", endpoint.value}, {"account", account.value}, {"profile", profile.value}} {
			if m.v == "" {
				missing = append(missing, m.name)
			}
		}
		if len(missing) > 0 {
			return nil, &Error{Code: "cloud_sign_incomplete", Message: "cloud signing needs an endpoint, an account and a profile; missing: " + strings.Join(missing, ", ") + " (--cloud-endpoint, --cloud-account, --cloud-profile, or ONEAPP_CLOUD_SIGN_ENDPOINT, _ACCOUNT, _PROFILE)", Usage: true}
		}
		if !strings.HasPrefix(strings.ToLower(endpoint.value), "https://") || len(endpoint.value) <= len("https://") {
			return nil, &Error{Code: "bad_cloud_endpoint", Message: "the cloud signing endpoint " + endpoint.value + " must be an https:// address, such as https://eus.codesigning.azure.net", Usage: true}
		}
		if goos != "windows" {
			return nil, &Error{Code: "cloud_sign_unavailable", Message: "cloud signing runs on Windows only (it uses signtool and Microsoft's signing client); package on a Windows machine, or sign with a certificate file", Usage: true}
		}
		plan.kind = signCloud
		plan.cloud.endpoint, plan.cloud.account, plan.cloud.profile = endpoint.value, account.value, profile.value
		if publisher == "" {
			return nil, &Error{Code: "publisher_required", Message: "cloud signing needs the certificate profile's subject as the publisher: --publisher \"CN=Name\" (or \"publisher\" in " + File + ")", Usage: true}
		}
		plan.publisher = publisher
	case thumb.value != "":
		clean := strings.NewReplacer(" ", "", ":", "").Replace(thumb.value)
		if !thumbprintPattern.MatchString(clean) {
			return nil, &Error{Code: "bad_thumbprint", Message: "the certificate thumbprint " + thumb.value + " must be 40 hexadecimal digits (the SHA-1 fingerprint the Windows certificate store shows)", Usage: true}
		}
		if goos != "windows" {
			return nil, &Error{Code: "cert_store_unavailable", Message: "a certificate in the Windows store can be used on Windows only; use --cert with a PFX file here", Usage: true}
		}
		plan.kind = signStore
		plan.thumbprint = strings.ToUpper(clean)
	case cert.value != "":
		plan.kind = signPFX
		if err := plan.loadPFX(cert.path(), file.Password); err != nil {
			return nil, err
		}
	}
	if plan.kind == signNone {
		plan.publisher = publisher
	}
	if plan.kind == signPFX || plan.kind == signStore {
		// The store signer is found later (it needs the Windows store).
		if plan.kind == signPFX {
			subject := subjectString(plan.cert)
			if publisher != "" && !sameDN(publisher, subject) {
				return nil, &Error{Code: "publisher_mismatch", Message: "the publisher " + publisher + " is not the certificate's subject " + subject + "; Windows installs a package only when they are equal. Use --publisher \"" + subject + "\" or leave the flag out", Usage: true}
			}
			plan.publisher = subject
		} else {
			plan.publisher = publisher // checked once the store certificate is found
		}
	}
	return plan, nil
}

func describeSigningFile() string {
	if p := signingFilePath(); p != "" {
		return "the signing file " + p
	}
	return "the per-user signing file"
}

// loadPFX reads the certificate file and checks it can sign a package.
func (plan *signingPlan) loadPFX(path, filePassword string) error {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return &Error{Code: "cert_missing", Message: "the certificate file " + path + " does not exist; give a .pfx with --cert or ONEAPP_WINDOWS_CERT", Usage: true}
	}
	if st.Size() > maxPFXSize {
		return &Error{Code: "cert_invalid", Message: path + " is larger than " + fmt.Sprint(maxPFXSize>>20) + " MiB and is not a certificate file", Usage: true}
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return &Error{Code: "cert_missing", Message: "the certificate file " + path + " cannot be read: " + err.Error(), Usage: true}
	}
	password := os.Getenv("ONEAPP_WINDOWS_CERT_PASSWORD")
	if password == "" {
		password = filePassword
	}
	certs, key, err := ParsePFX(b, password)
	switch {
	case errors.Is(err, errPFXPassword):
		return &Error{Code: "cert_password", Message: "the password does not open " + path + "; set ONEAPP_WINDOWS_CERT_PASSWORD, or \"password\" in " + describeSigningFile(), Usage: true}
	case err != nil:
		return &Error{Code: "cert_invalid", Message: path + " is not a PKCS #12 (.pfx) file this tool can read: " + err.Error(), Usage: true}
	}
	signer, _ := key.(crypto.Signer)
	if signer == nil {
		return &Error{Code: "cert_no_key", Message: path + " holds no private key; export the certificate with its private key", Usage: true}
	}
	var leaf *x509.Certificate
	for _, c := range certs {
		if pk, ok := c.PublicKey.(interface{ Equal(crypto.PublicKey) bool }); ok && pk.Equal(signer.Public()) {
			leaf = c
			break
		}
	}
	if leaf == nil {
		return &Error{Code: "cert_no_key", Message: path + " holds no certificate for its private key", Usage: true}
	}
	now := time.Now()
	if now.After(leaf.NotAfter) {
		return &Error{Code: "cert_expired", Message: "the certificate in " + path + " expired on " + leaf.NotAfter.UTC().Format("2006-01-02") + "; use a certificate that is still valid", Usage: true}
	}
	if now.Before(leaf.NotBefore) {
		return &Error{Code: "cert_not_yet_valid", Message: "the certificate in " + path + " is valid from " + leaf.NotBefore.UTC().Format("2006-01-02"), Usage: true}
	}
	if !canSignCode(leaf) {
		return &Error{Code: "cert_not_code_signing", Message: "the certificate in " + path + " is not for code signing (its extended key usage lacks Code Signing); make one with that usage", Usage: true}
	}
	plan.cert, plan.signer = leaf, signer
	plan.chain = []*x509.Certificate{leaf}
	for _, c := range certs {
		if c != leaf {
			plan.chain = append(plan.chain, c)
		}
	}
	return nil
}

// canSignCode: a certificate without an extended key usage is valid for every
// purpose (RFC 5280 4.2.1.12); one with it needs Code Signing or Any.
func canSignCode(c *x509.Certificate) bool {
	if len(c.ExtKeyUsage) == 0 && len(c.UnknownExtKeyUsage) == 0 {
		return true
	}
	return slices.Contains(c.ExtKeyUsage, x509.ExtKeyUsageCodeSigning) || slices.Contains(c.ExtKeyUsage, x509.ExtKeyUsageAny)
}

// --- distinguished names ---------------------------------------------------

var dnShortNames = map[string]string{
	"2.5.4.3": "CN", "2.5.4.6": "C", "2.5.4.7": "L", "2.5.4.8": "S", "2.5.4.9": "STREET", "2.5.4.10": "O", "2.5.4.11": "OU",
	"2.5.4.5": "SERIALNUMBER", "2.5.4.4": "SN", "2.5.4.42": "G", "2.5.4.12": "T", "0.9.2342.19200300.100.1.25": "DC",
	"1.2.840.113549.1.9.1": "E",
}

// subjectString writes a certificate's subject the way Windows does: the
// attributes in certificate order, separated by ", ", a value quoted when it
// holds a separator. A package's Publisher must equal it.
func subjectString(c *x509.Certificate) string {
	var seq pkix.RDNSequence
	if _, err := asn1.Unmarshal(c.RawSubject, &seq); err != nil {
		return c.Subject.String()
	}
	var parts []string
	for _, rdn := range seq {
		var multi []string
		for _, atv := range rdn {
			name := dnShortNames[atv.Type.String()]
			if name == "" {
				name = atv.Type.String()
			}
			v, _ := atv.Value.(string)
			multi = append(multi, name+"="+quoteDNValue(v))
		}
		parts = append(parts, strings.Join(multi, " + "))
	}
	return strings.Join(parts, ", ")
}

func quoteDNValue(v string) string {
	if v == "" || strings.ContainsAny(v, ",+=\"\\<>#;\n") || v != strings.TrimSpace(v) {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

// parseDN reads "CN=Name, O=Org" (quoted values and backslash escapes
// allowed, "," or ";" between attributes) into attribute and value pairs.
// Attribute names are upper-cased; the pairs keep their order.
func parseDN(s string) ([][2]string, bool) {
	var out [][2]string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',' || s[i] == ';') {
			i++
		}
		if i >= len(s) {
			break
		}
		eq := strings.IndexByte(s[i:], '=')
		if eq < 0 {
			return nil, false
		}
		name := strings.ToUpper(strings.TrimSpace(s[i : i+eq]))
		i += eq + 1
		for i < len(s) && s[i] == ' ' {
			i++
		}
		var val strings.Builder
		if i < len(s) && s[i] == '"' {
			i++
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						val.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				val.WriteByte(s[i])
				i++
			}
		} else {
			for i < len(s) && s[i] != ',' && s[i] != ';' {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				val.WriteByte(s[i])
				i++
			}
		}
		out = append(out, [2]string{name, strings.TrimSpace(val.String())})
	}
	return out, len(out) > 0
}

// sameDN reports whether two distinguished names have the same attributes in
// the same order, ignoring case of the attribute names and of the values.
func sameDN(a, b string) bool {
	pa, ok1 := parseDN(a)
	pb, ok2 := parseDN(b)
	if !ok1 || !ok2 || len(pa) != len(pb) {
		return false
	}
	for i := range pa {
		if pa[i][0] != pb[i][0] || !strings.EqualFold(pa[i][1], pb[i][1]) {
			return false
		}
	}
	return true
}

// publisherDisplayName is the first common name of the publisher, or the whole
// string when it has none.
func publisherDisplayName(pub string) string {
	if dn, ok := parseDN(pub); ok {
		for _, a := range dn {
			if a[0] == "CN" {
				return a[1]
			}
		}
		return dn[0][1]
	}
	return pub
}

// goosNow is the system the tool runs on; a variable so tests can ask what
// another system would say.
var goosNow = runtime.GOOS
