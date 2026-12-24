package pack

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMSIXVersion(t *testing.T) {
	for in, want := range map[string]string{"1": "1.0.0.0", "1.2": "1.2.0.0", "2.3.4": "2.3.4.0", "1.2.3.4": "1.2.3.4"} {
		if got, err := msixVersion(in); err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "1.2.3.4.5", "1.0.0-beta", "v1", "70000.0", "1..2"} {
		if _, err := msixVersion(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDistinguishedNames(t *testing.T) {
	if !sameDN("CN=Kit Test", "cn=kit test") || sameDN("CN=A", "CN=B") || sameDN("CN=A, O=B", "O=B, CN=A") {
		t.Fatal("sameDN")
	}
	if pairs, ok := parseDN(`CN="Name, LLC", O=Org`); !ok || len(pairs) != 2 || pairs[0][1] != "Name, LLC" {
		t.Fatalf("quoted value: %v", pairs)
	}
	if _, ok := parseDN("nonsense"); ok {
		t.Fatal("a name with no = parses")
	}
	if got := publisherDisplayName("O=Org, CN=Kit Test"); got != "Kit Test" {
		t.Fatalf("display name %q", got)
	}
	if got := quoteDNValue("Name, LLC"); got != `"Name, LLC"` {
		t.Fatal(got)
	}
}

// fixture writes the project a package build needs and returns its folder.
func msixProject(t *testing.T, json string) string {
	t.Helper()
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	for name, data := range map[string]string{"icon.png": buf.String(), "go.mod": "module msixtest\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() {}\n", File: json} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPackageMSIXUnsignedAndSigned(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Windows program")
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("ONEAPP_SIGNING_CONFIG", filepath.Join(t.TempDir(), "none.json"))
	dir := msixProject(t, `{"id": "org.example.msixtest", "name": "Msix Test", "icon": "icon.png", "version": "2.1.0", "publisher": "CN=Example"}`)
	out := filepath.Join(dir, "out")
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "msix", Output: out, RID: "win-arm64"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Signed != "false" || res.Version != "2.1.0.0" || res.Package != "org.example.msixtest" || len(res.Notes) == 0 {
		t.Fatalf("%+v", res)
	}
	zr, err := zip.OpenReader(res.File)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	read := func(name string) string {
		for _, f := range zr.File {
			if f.Name == name {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				rc.Close()
				return string(b)
			}
		}
		t.Fatalf("%s is not in the package", name)
		return ""
	}
	if m := read("AppxManifest.xml"); !strings.Contains(m, `<Identity Name="org.example.msixtest" Publisher="CN=Example" Version="2.1.0.0" ProcessorArchitecture="arm64" />`) || !strings.Contains(m, `Executable="MsixTest.exe"`) {
		t.Fatalf("manifest:\n%s", m)
	}
	// Every block hash in the map is the SHA-256 of that 64 KiB block of the file.
	bm := read("AppxBlockMap.xml")
	for _, f := range zr.File {
		if f.Name == "AppxBlockMap.xml" || f.Name == "[Content_Types].xml" {
			continue
		}
		data := read(f.Name)
		m := regexp.MustCompile(`<File Name="` + regexp.QuoteMeta(strings.ReplaceAll(f.Name, "/", `\`)) + `" Size="(\d+)" LfhSize="(\d+)">(.*?)</File>`).FindStringSubmatch(bm)
		if m == nil {
			t.Fatalf("%s is not in the block map", f.Name)
		}
		var want []string
		for off := 0; off < len(data); off += blockSize {
			h := sha256.Sum256([]byte(data[off:min(off+blockSize, len(data))]))
			want = append(want, base64.StdEncoding.EncodeToString(h[:]))
		}
		var got []string
		for _, h := range regexp.MustCompile(`Hash="([^"]+)"`).FindAllStringSubmatch(m[3], -1) {
			got = append(got, h[1])
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s: block hashes differ", f.Name)
		}
	}

	// Signed with a certificate file, then read back by openssl (an independent reader of the CMS).
	pfx := testPFX(t, "secret")
	t.Setenv("ONEAPP_WINDOWS_CERT_PASSWORD", "secret")
	res, err = Package(context.Background(), PackageOptions{Dir: dir, Format: "msix", Output: filepath.Join(dir, "out2"), Signing: SigningFlags{Cert: pfx, Publisher: "CN=Test Signer, O=Example"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Signed != "true" || res.Publisher != "CN=Test Signer, O=Example" {
		t.Fatalf("%+v", res)
	}
	zr2, err := zip.OpenReader(res.File)
	if err != nil {
		t.Fatal(err)
	}
	defer zr2.Close()
	last := zr2.File[len(zr2.File)-1]
	if last.Name != "AppxSignature.p7x" {
		t.Fatalf("the last entry is %s", last.Name)
	}
	rc, _ := last.Open()
	p7x, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.HasPrefix(p7x, []byte("PKCX")) {
		t.Fatal("the signature does not start with PKCX")
	}
	if openssl, err := exec.LookPath("openssl"); err == nil {
		// The signed content is a SEQUENCE, not data: OpenSSL 3.0 cannot digest
		// it where it is embedded, so it is handed over beside the signature.
		sig, content := detach(t, p7x[4:])
		der, body := filepath.Join(dir, "sig.der"), filepath.Join(dir, "content.bin")
		os.WriteFile(der, sig, 0o644)
		os.WriteFile(body, content, 0o644)
		if out, err := exec.Command(openssl, "smime", "-verify", "-binary", "-inform", "DER", "-in", der, "-content", body, "-noverify", "-out", os.DevNull).CombinedOutput(); err != nil {
			t.Fatalf("openssl does not verify the signature: %v\n%s", err, out)
		}
	}
	checkSignedDigests(t, res.File, p7x)
	// A different publisher than the certificate's subject is refused before anything is built.
	_, err = Package(context.Background(), PackageOptions{Dir: dir, Format: "msix", Output: out, Signing: SigningFlags{Cert: pfx, Publisher: "CN=Someone Else"}})
	var pe *Error
	if !errors.As(err, &pe) || pe.Code != "publisher_mismatch" {
		t.Fatalf("publisher mismatch: %v", err)
	}
}

func TestSigningErrors(t *testing.T) {
	t.Setenv("ONEAPP_SIGNING_CONFIG", filepath.Join(t.TempDir(), "none.json"))
	for _, k := range []string{"ONEAPP_WINDOWS_CERT", "ONEAPP_WINDOWS_CERT_PASSWORD", "ONEAPP_WINDOWS_CERT_THUMBPRINT", "ONEAPP_CLOUD_SIGN_ENDPOINT", "ONEAPP_CLOUD_SIGN_ACCOUNT", "ONEAPP_CLOUD_SIGN_PROFILE", "ONEAPP_TIMESTAMP_URL"} {
		t.Setenv(k, "")
	}
	p := &Project{Dir: t.TempDir()}
	for _, c := range []struct {
		name  string
		flags SigningFlags
		goos  string
		code  string
	}{
		{"missing file", SigningFlags{Cert: "/nonexistent/x.pfx"}, "linux", "cert_missing"},
		{"two ways", SigningFlags{Cert: "a.pfx", Thumbprint: strings.Repeat("a", 40)}, "linux", "cert_conflict"},
		{"short thumbprint", SigningFlags{Thumbprint: "ABCDEF0123"}, "linux", "bad_thumbprint"},
		{"store on linux", SigningFlags{Thumbprint: strings.Repeat("a", 40)}, "linux", "cert_store_unavailable"},
		{"half a cloud setting", SigningFlags{CloudEndpoint: "https://x.example"}, "windows", "cloud_sign_incomplete"},
		{"insecure endpoint", SigningFlags{CloudEndpoint: "http://x", CloudAccount: "a", CloudProfile: "p"}, "windows", "bad_cloud_endpoint"},
		{"cloud on linux", SigningFlags{CloudEndpoint: "https://x", CloudAccount: "a", CloudProfile: "p"}, "linux", "cloud_sign_unavailable"},
	} {
		_, err := planSigning(p, c.flags, c.goos)
		var pe *Error
		if !errors.As(err, &pe) || pe.Code != c.code || !pe.Usage {
			t.Errorf("%s: %v, want %s", c.name, err, c.code)
		}
	}
	// A password-protected file with no password is a password error, with the right password it signs.
	pfx := testPFX(t, "secret")
	if _, err := planSigning(p, SigningFlags{Cert: pfx}, "linux"); err == nil || !strings.Contains(err.Error(), "cert_password") {
		t.Errorf("no password: %v", err)
	}
	t.Setenv("ONEAPP_WINDOWS_CERT_PASSWORD", "secret")
	plan, err := planSigning(p, SigningFlags{Cert: pfx}, "linux")
	if err != nil || plan.kind != signPFX || !sameDN(plan.publisher, "CN=Test Signer, O=Example") {
		t.Errorf("plan %+v, %v", plan, err)
	}
}

func TestScalePNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, A: 255})
		}
	}
	b, err := scalePNG(src, 50)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 50 || img.Bounds().Dy() != 50 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	// A wide image is fitted and centred: the middle is opaque, the top row is not.
	if _, _, _, a := img.At(25, 25).RGBA(); a == 0 {
		t.Fatal("the middle is transparent")
	}
	if _, _, _, a := img.At(25, 0).RGBA(); a != 0 {
		t.Fatal("the margin is opaque")
	}
}

// A fake time-stamp service answering a granted response with a token over the request's imprint.
func tsaServer(t *testing.T, mutate func(imprint []byte, nonce *big.Int) (*big.Int, []byte)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Version int
			Imprint struct {
				Alg  asn1.RawValue
				Hash []byte
			}
			Nonce *big.Int
			Cert  bool
		}
		if _, err := asn1.Unmarshal(body, &req); err != nil || r.Header.Get("Content-Type") != "application/timestamp-query" {
			http.Error(w, "bad", 400)
			return
		}
		nonce, hash := mutate(req.Imprint.Hash, req.Nonce)
		tst := derSeq(derInt(1), derOID(asn1.ObjectIdentifier{1, 2, 3}), derSeq(derSHA256Alg(), derOctets(hash)), derInt(5), []byte{0x18, 0x0f, '2', '0', '2', '6', '1', '2', '0', '6', '0', '0', '0', '0', '0', '0', 'Z'}, derBigInt(nonce))
		token := derSeq(derOID(oidSignedData), derTLV(0xA0, derSeq(derInt(3), derSet(), derSeq(derOID(oidTSTInfo), derTLV(0xA0, derOctets(tst))))))
		w.Header().Set("Content-Type", "application/timestamp-reply")
		w.Write(derSeq(derSeq(derInt(0)), token))
	}))
}

func TestTimestampToken(t *testing.T) {
	good := tsaServer(t, func(h []byte, n *big.Int) (*big.Int, []byte) { return n, h })
	defer good.Close()
	imprint := sha256.Sum256([]byte("signature"))
	if tok, err := timestampToken(context.Background(), good.URL, imprint); err != nil || len(tok) == 0 {
		t.Fatalf("%v", err)
	}
	wrongNonce := tsaServer(t, func(h []byte, n *big.Int) (*big.Int, []byte) { return new(big.Int).Add(n, big.NewInt(1)), h })
	defer wrongNonce.Close()
	if _, err := timestampToken(context.Background(), wrongNonce.URL, imprint); err == nil || !strings.Contains(err.Error(), "nonce") {
		t.Fatalf("a token with another nonce: %v", err)
	}
	wrongHash := tsaServer(t, func(h []byte, n *big.Int) (*big.Int, []byte) { return n, make([]byte, 32) })
	defer wrongHash.Close()
	if _, err := timestampToken(context.Background(), wrongHash.URL, imprint); err == nil || !strings.Contains(err.Error(), "different digest") {
		t.Fatalf("a token for another digest: %v", err)
	}
	if _, err := timestampToken(context.Background(), "ftp://example.org/", imprint); err == nil {
		t.Fatal("an ftp address is accepted")
	}
}

func FuzzCheckToken(f *testing.F) {
	f.Add([]byte{0x30, 0x00})
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = checkToken(b, [32]byte{}, big.NewInt(1))
	})
}

// checkSignedDigests recomputes the digests a signed package's signature holds
// from the file itself: the data before the signature entry, and the central
// directory without the signature's record followed by the zip64 end records
// as they are for the unsigned package, which is what Windows verifies.
// detach rewrites a SignedData so that its content is outside it, and returns
// the content's value octets, which the message digest covers (RFC 5652 5.4).
func detach(t *testing.T, der []byte) (signature, content []byte) {
	t.Helper()
	children := func(b []byte) (out []asn1.RawValue) {
		for len(b) > 0 {
			var v asn1.RawValue
			rest, err := asn1.Unmarshal(b, &v)
			if err != nil {
				t.Fatal(err)
			}
			out, b = append(out, v), rest
		}
		return out
	}
	outer := children(children(der)[0].Bytes) // ContentInfo
	signed := children(children(outer[1].Bytes)[0].Bytes)
	inner := children(signed[2].Bytes) // encapsulated ContentInfo
	content = children(inner[1].Bytes)[0].Bytes
	parts := [][]byte{signed[0].FullBytes, signed[1].FullBytes, derSeq(inner[0].FullBytes)}
	for _, p := range signed[3:] {
		parts = append(parts, p.FullBytes)
	}
	return derSeq(outer[0].FullBytes, derTLV(0xA0, derSeq(parts...))), content
}

func checkSignedDigests(t *testing.T, file string, p7x []byte) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	e64 := bytes.LastIndex(b, []byte("PK\x06\x06"))
	if e64 < 0 {
		t.Fatal("no zip64 end record")
	}
	count := int(le.Uint64(b[e64+32:]))
	cdOff := int(le.Uint64(b[e64+48:]))
	cd := b[cdOff:e64]
	pos, last := 0, 0
	for i := 0; i < count; i++ {
		last = pos
		pos += 46 + int(le.Uint16(cd[pos+28:])) + int(le.Uint16(cd[pos+30:])) + int(le.Uint16(cd[pos+32:]))
	}
	sigOff := int(le.Uint32(cd[last+42:]))
	unsigned := cd[:last]
	tail := append([]byte(nil), b[e64:]...)
	le.PutUint64(tail[24:], uint64(count-1))
	le.PutUint64(tail[32:], uint64(count-1))
	le.PutUint64(tail[40:], uint64(len(unsigned)))
	le.PutUint64(tail[48:], uint64(sigOff))
	le.PutUint64(tail[64:], uint64(sigOff+len(unsigned)))
	i := bytes.Index(p7x, []byte("APPXAXPC"))
	if i < 0 {
		t.Fatal("no digest blob in the signature")
	}
	blob := p7x[i+4:]
	want := func(n int) []byte { return blob[n*36+4 : n*36+36] }
	files := sha256.Sum256(b[:sigOff])
	dir := sha256.Sum256(append(append([]byte(nil), unsigned...), tail...))
	if !bytes.Equal(want(0), files[:]) {
		t.Error("AXPC differs from the file data")
	}
	if !bytes.Equal(want(1), dir[:]) {
		t.Error("AXCD differs from the central directory and end records")
	}
}

// Bundled files land in the package root beside the program and in the block map.
func TestPackageMSIXBundledFiles(t *testing.T) {
	t.Setenv("ONEAPP_SIGNING_CONFIG", filepath.Join(t.TempDir(), "none.json"))
	dir := msixProject(t, `{"id": "org.example.msixfiles", "name": "Msix Files", "icon": "icon.png", "publisher": "CN=Example", "files": [{"src": "helper/rec.exe"}, {"src": "helper/model.bin", "dst": "models/model.bin"}]}`)
	if err := os.MkdirAll(filepath.Join(dir, "helper"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "helper", "rec.exe"), []byte("MZ helper"), 0o755)
	model := bytes.Repeat([]byte{7}, blockSize+10)
	os.WriteFile(filepath.Join(dir, "helper", "model.bin"), model, 0o644)
	pre := filepath.Join(dir, "prog.exe")
	os.WriteFile(pre, []byte("MZ program"), 0o755)
	t.Setenv("ONEAPP_PREBUILT_EXE", pre)
	res, err := Package(context.Background(), PackageOptions{Dir: dir, Format: "msix", Output: filepath.Join(dir, "out")})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(res.File)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var bm string
	found := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		found[f.Name] = b
		if f.Name == "AppxBlockMap.xml" {
			bm = string(b)
		}
	}
	if string(found["rec.exe"]) != "MZ helper" || !bytes.Equal(found["models/model.bin"], model) {
		t.Fatalf("bundled files not in the package: %v", len(found))
	}
	for _, n := range []string{`<File Name="rec.exe"`, `<File Name="models\model.bin"`} {
		if !strings.Contains(bm, n) {
			t.Errorf("block map lacks %s", n)
		}
	}
}
