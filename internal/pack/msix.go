package pack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// An MSIX package (the Open Packaging Conventions zip Windows 10 installs, with
// the AppxManifest.xml, AppxBlockMap.xml and [Content_Types].xml parts): written
// here, with no Windows SDK needed to produce the file.

const (
	appxManifestName  = "AppxManifest.xml"
	appxBlockMapName  = "AppxBlockMap.xml"
	appxSignatureName = "AppxSignature.p7x"
	contentTypesName  = "[Content_Types].xml"
	blockSize         = 64 * 1024 // the block map hashes the files in 64 KiB blocks
	maxPackageSize    = 3 << 30   // the zip is written without ZIP64
)

// msixRID maps a Windows runtime identifier to the manifest's architecture
// name and GOARCH.
func msixRID(rid string) (manifestArch, goarch string, err error) {
	switch rid {
	case "", "win-x64", "win-amd64":
		return "x64", "amd64", nil
	case "win-arm64":
		return "arm64", "arm64", nil
	}
	return "", "", &Error{Code: "invalid_rid", Message: "rid " + rid + " is not supported for MSIX; use win-x64 or win-arm64", Usage: true}
}

var msixVersionPattern = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,5}){0,3}$`)

// msixVersion pads the project's version to the four numbers a package needs.
func msixVersion(v string) (string, error) {
	if !msixVersionPattern.MatchString(v) {
		return "", projectErr("invalid_version", "version %q must be one to four numbers separated by dots (1.2.3) for an MSIX package", v)
	}
	parts := strings.Split(v, ".")
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	for _, p := range parts {
		if n, _ := strconv.Atoi(p); n > 65535 {
			return "", projectErr("invalid_version", "version %q: each number must be at most 65535", v)
		}
	}
	return strings.Join(parts, "."), nil
}

var identityUnsafe = regexp.MustCompile(`[^A-Za-z0-9.-]`)

// msixIdentity turns the application id into a package identity name (letters,
// digits, dot and dash, 3 to 50 characters).
func msixIdentity(id string) (string, error) {
	n := identityUnsafe.ReplaceAllString(id, "-")
	if len(n) < 3 || len(n) > 50 {
		return "", projectErr("invalid_id", "id %q makes a package name of %d characters; an MSIX package name has 3 to 50", id, len(n))
	}
	return n, nil
}

var exeUnsafe = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// msixExeName is the program's file name in the package: the display name
// without spaces and other characters a file name should not need.
func msixExeName(p *Project) string {
	n := exeUnsafe.ReplaceAllString(p.Name, "")
	if n == "" || strings.HasPrefix(n, ".") {
		n = "app" + n
	}
	return n + ".exe"
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// attr is an XML attribute value in double quotes.
func attr(s string) string { return `"` + xmlEscape(s) + `"` }

// logoSizes are the images the manifest names, besides the icon itself.
var logoSizes = []struct {
	name string
	size int
}{
	{"Assets/StoreLogo.png", 50},
	{"Assets/Square44x44Logo.png", 44},
	{"Assets/Square150x150Logo.png", 150},
}

func msixManifest(p *Project, identity, version, arch, publisher, exe string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	b.WriteString(`<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10" xmlns:uap3="http://schemas.microsoft.com/appx/manifest/uap/windows10/3" xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities" IgnorableNamespaces="uap uap3 rescap">` + "\n")
	fmt.Fprintf(&b, "  <Identity Name=%s Publisher=%s Version=%s ProcessorArchitecture=%s />\n", attr(identity), attr(publisher), attr(version), attr(arch))
	b.WriteString("  <Properties>\n")
	fmt.Fprintf(&b, "    <DisplayName>%s</DisplayName>\n", xmlEscape(p.Name))
	fmt.Fprintf(&b, "    <PublisherDisplayName>%s</PublisherDisplayName>\n", xmlEscape(publisherDisplayName(publisher)))
	b.WriteString("    <Logo>Assets\\StoreLogo.png</Logo>\n  </Properties>\n")
	b.WriteString(`  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.17763.0" MaxVersionTested="10.0.22621.0" />
  </Dependencies>
  <Resources>
    <Resource Language="en-us" />
  </Resources>
`)
	b.WriteString("  <Applications>\n")
	fmt.Fprintf(&b, `    <Application Id="App" Executable=%s EntryPoint="Windows.FullTrustApplication">`+"\n", attr(exe))
	fmt.Fprintf(&b, `      <uap:VisualElements DisplayName=%s Description=%s BackgroundColor="transparent" Square150x150Logo="Assets\Square150x150Logo.png" Square44x44Logo="Assets\Square44x44Logo.png" />`+"\n", attr(p.Name), attr(p.Comment))
	if len(p.URLSchemes) > 0 || len(p.DocumentTypes) > 0 {
		b.WriteString("      <Extensions>\n")
		for _, s := range p.URLSchemes {
			fmt.Fprintf(&b, `        <uap:Extension Category="windows.protocol"><uap:Protocol Name=%s /></uap:Extension>`+"\n", attr(s))
		}
		b.WriteString(msixDocuments(p.DocumentTypes))
		b.WriteString("      </Extensions>\n")
	}
	b.WriteString("    </Application>\n  </Applications>\n")
	b.WriteString("  <Capabilities>\n    <rescap:Capability Name=\"runFullTrust\" />\n  </Capabilities>\n</Package>\n")
	return []byte(b.String())
}

func msixContentTypes(files []zipFile, signed bool) []byte {
	seen := map[string]bool{}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	types := map[string]string{"png": "image/png", "exe": "application/x-msdownload", "dll": "application/x-msdownload", "json": "application/json", "xml": "application/xml", "svg": "image/svg+xml", "txt": "text/plain"}
	for _, f := range files {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(f.name)), ".")
		if ext == "" || seen[ext] || f.name == appxManifestName || f.name == appxBlockMapName {
			continue
		}
		seen[ext] = true
		ct := types[ext]
		if ct == "" {
			ct = "application/octet-stream"
		}
		fmt.Fprintf(&b, `<Default Extension=%s ContentType=%s />`, attr(ext), attr(ct))
	}
	b.WriteString(`<Override PartName="/AppxManifest.xml" ContentType="application/vnd.ms-appx.manifest+xml" />`)
	b.WriteString(`<Override PartName="/AppxBlockMap.xml" ContentType="application/vnd.ms-appx.blockmap+xml" />`)
	if signed {
		b.WriteString(`<Override PartName="/AppxSignature.p7x" ContentType="application/vnd.ms-appx.signature" />`)
	}
	b.WriteString(`</Types>`)
	return []byte(b.String())
}

// msixBlockMap lists each file with the SHA-256 of each 64 KiB block of its
// contents. Files are stored, not compressed, so no block has a compressed size.
func msixBlockMap(files []zipFile) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<BlockMap xmlns="http://schemas.microsoft.com/appx/2010/blockmap" HashMethod="http://www.w3.org/2001/04/xmlenc#sha256">`)
	for _, f := range files {
		fmt.Fprintf(&b, `<File Name=%s Size="%d" LfhSize="%d">`, attr(strings.ReplaceAll(f.name, "/", `\`)), len(f.data), localHeaderSize(f.name))
		for off := 0; off < len(f.data); off += blockSize {
			end := min(off+blockSize, len(f.data))
			h := sha256.Sum256(f.data[off:end])
			fmt.Fprintf(&b, `<Block Hash=%s />`, attr(base64.StdEncoding.EncodeToString(h[:])))
		}
		b.WriteString(`</File>`)
	}
	b.WriteString(`</BlockMap>`)
	return []byte(b.String())
}

// --- the zip container --------------------------------------------------------

type zipFile struct {
	name string
	data []byte
}

func localHeaderSize(name string) int { return 30 + len(name) }

// zipTimes are the DOS date and time of every entry: fixed, so the same input
// gives the same bytes (SOURCE_DATE_EPOCH, when set, is the time).
func zipTimes() (date, tm uint16) {
	t := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if v, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil && v >= 315532800 {
		t = time.Unix(v, 0).UTC()
	}
	return uint16(t.Year()-1980)<<9 | uint16(t.Month())<<5 | uint16(t.Day()), uint16(t.Hour())<<11 | uint16(t.Minute())<<5 | uint16(t.Second()/2)
}

// zipLayout is the result of writing stored entries: the bytes up to the
// central directory, the entries' directory records and their sizes.
type zipLayout struct {
	body    bytes.Buffer
	central bytes.Buffer
	count   int
}

func (z *zipLayout) add(f zipFile) {
	date, tm := zipTimes()
	crc := crc32.ChecksumIEEE(f.data)
	off := uint32(z.body.Len())
	le := binary.LittleEndian
	h := make([]byte, 30)
	le.PutUint32(h[0:], 0x04034b50)
	le.PutUint16(h[4:], 20)
	le.PutUint16(h[10:], tm)
	le.PutUint16(h[12:], date)
	le.PutUint32(h[14:], crc)
	le.PutUint32(h[18:], uint32(len(f.data)))
	le.PutUint32(h[22:], uint32(len(f.data)))
	le.PutUint16(h[26:], uint16(len(f.name)))
	z.body.Write(h)
	z.body.WriteString(f.name)
	z.body.Write(f.data)
	c := make([]byte, 46)
	le.PutUint32(c[0:], 0x02014b50)
	le.PutUint16(c[4:], 45)
	le.PutUint16(c[6:], 20)
	le.PutUint16(c[12:], tm)
	le.PutUint16(c[14:], date)
	le.PutUint32(c[16:], crc)
	le.PutUint32(c[20:], uint32(len(f.data)))
	le.PutUint32(c[24:], uint32(len(f.data)))
	le.PutUint16(c[28:], uint16(len(f.name)))
	le.PutUint32(c[42:], off)
	z.central.Write(c)
	z.central.WriteString(f.name)
	z.count++
}

func (z *zipLayout) finish(extraCentral []byte, extraCount int) []byte {
	var out bytes.Buffer
	out.Write(z.body.Bytes())
	cdStart := out.Len()
	out.Write(z.central.Bytes())
	out.Write(extraCentral)
	e := make([]byte, 22)
	le := binary.LittleEndian
	le.PutUint32(e[0:], 0x06054b50)
	le.PutUint16(e[8:], uint16(z.count+extraCount))
	le.PutUint16(e[10:], uint16(z.count+extraCount))
	le.PutUint32(e[12:], uint32(z.central.Len()+len(extraCentral)))
	le.PutUint32(e[16:], uint32(cdStart))
	out.Write(e)
	return out.Bytes()
}

// --- images ---------------------------------------------------------------------

// scalePNG draws the image into a size x size square, scaled to fit and
// centred, by averaging the source pixels each target pixel covers.
func scalePNG(src image.Image, size int) ([]byte, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("the icon has no pixels")
	}
	scale := float64(size) / float64(max(w, h))
	tw, th := max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	ox, oy := (size-tw)/2, (size-th)/2
	for y := 0; y < th; y++ {
		y0, y1 := y*h/th, max((y+1)*h/th, y*h/th+1)
		for x := 0; x < tw; x++ {
			x0, x1 := x*w/tw, max((x+1)*w/tw, x*w/tw+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					pr, pg, pb, pa := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, a, n = r+uint64(pr), g+uint64(pg), bl+uint64(pb), a+uint64(pa), n+1
				}
			}
			// Premultiplied sums back to straight colour.
			if a == 0 {
				continue
			}
			dst.SetNRGBA(ox+x, oy+y, color.NRGBA{
				R: uint8(min(r*255/a, 255)), G: uint8(min(g*255/a, 255)), B: uint8(min(bl*255/a, 255)), A: uint8(a * 255 / (n * 65535)),
			})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// --- the package ---------------------------------------------------------------

// packageMSIX builds the program for Windows and writes the package.
func packageMSIX(ctx context.Context, o PackageOptions, p *Project) (*PackageResult, error) {
	manifestArch, goarch, err := msixRID(o.RID)
	if err != nil {
		return nil, err
	}
	plan, err := planSigning(p, o.Signing, goosNow)
	if err != nil {
		return nil, err
	}
	if plan.kind == signStore || plan.kind == signCloud {
		if err := plan.prepareWindowsSigning(ctx, p); err != nil {
			return nil, err
		}
	}
	if plan.publisher == "" {
		return nil, &Error{Code: "publisher_required", Message: "an MSIX package needs a publisher: pass --publisher \"CN=Name\", or set \"publisher\" in " + File + " (with a certificate configured it is the certificate's subject)", Usage: true}
	}
	if _, ok := parseDN(plan.publisher); !ok {
		return nil, &Error{Code: "invalid_publisher", Message: "the publisher " + plan.publisher + " must be a distinguished name such as CN=Name", Usage: true}
	}
	version, err := msixVersion(p.Version)
	if err != nil {
		return nil, err
	}
	identity, err := msixIdentity(p.ID)
	if err != nil {
		return nil, err
	}
	icon, err := p.LoadIcon()
	if err != nil {
		return nil, err
	}
	if icon == nil || icon.SVG {
		return nil, projectErr("icon_required", "an MSIX package needs a PNG icon; set \"icon\" in %s to a PNG file", File)
	}
	iconBytes, err := os.ReadFile(icon.Path)
	if err != nil {
		return nil, err
	}
	iconImg, err := png.Decode(bytes.NewReader(iconBytes))
	if err != nil {
		return nil, projectErr("icon_invalid", "the icon %s is not a readable PNG: %v", icon.Path, err)
	}

	out := o.Output
	if out == "" {
		out = "."
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "oneapp-msix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	exePath := filepath.Join(work, "app.exe")
	bo := BuildOptions{Dir: p.Dir, Package: p.Main, Output: exePath, GOOS: "windows", GOARCH: goarch, Release: !o.Debug, GUI: true, Ldflags: p.stamp()}
	if o.Debug {
		bo.Tags = []string{"oneapp_debug"}
	}
	if err := Build(ctx, bo); err != nil {
		return nil, err
	}
	exe, err := os.ReadFile(exePath)
	if err != nil {
		return nil, err
	}
	exeName := msixExeName(p)

	files := []zipFile{{exeName, exe}, {"Assets/Logo.png", iconBytes}}
	for _, l := range logoSizes {
		b, err := scalePNG(iconImg, l.size)
		if err != nil {
			return nil, err
		}
		files = append(files, zipFile{l.name, b})
	}
	// Files from the project's "files" list sit beside the program, in the package root.
	reserved := []string{exeName, "Assets/Logo.png", appxManifestName, appxBlockMapName, contentTypesName, appxSignatureName}
	for _, l := range logoSizes {
		reserved = append(reserved, l.name)
	}
	bundled, err := p.BundledFiles(reserved...)
	if err != nil {
		return nil, err
	}
	for _, f := range bundled {
		files = append(files, zipFile{f.Path, f.Data})
	}
	files = append(files, zipFile{appxManifestName, msixManifest(p, identity, version, manifestArch, plan.publisher, exeName)})
	var total int
	for _, f := range files {
		total += len(f.data)
	}
	if total > maxPackageSize {
		return nil, &Error{Code: "package_too_large", Message: "the package would be larger than 3 GiB"}
	}
	signed := plan.kind != signNone
	// A certificate file or a store certificate signs inside this tool; the
	// cloud service signs the finished file through signtool.
	inPackageSigning := plan.kind == signPFX || plan.kind == signStore
	blockMap := msixBlockMap(files)
	contentTypes := msixContentTypes(files, inPackageSigning)

	var z zipLayout
	for _, f := range files {
		z.add(f)
	}
	z.add(zipFile{appxBlockMapName, blockMap})
	z.add(zipFile{contentTypesName, contentTypes})
	var data []byte
	timestamped := false
	if inPackageSigning {
		digests := AppxDigests{
			Files:        sha256.Sum256(z.body.Bytes()),
			Directory:    sha256.Sum256(append(append([]byte(nil), z.central.Bytes()...), zip64Tail(z.count, z.central.Len(), z.body.Len(), z.body.Len()+z.central.Len())...)),
			ContentTypes: sha256.Sum256(contentTypes),
			BlockMap:     sha256.Sum256(blockMap),
		}
		var stamp func([32]byte) ([]byte, error)
		if plan.timestampURL != "" {
			stamp = func(imprint [32]byte) ([]byte, error) {
				tok, err := timestampToken(ctx, plan.timestampURL, imprint)
				if err != nil {
					return nil, &Error{Code: "timestamp_failed", Message: "the time-stamp service " + plan.timestampURL + " did not answer: " + err.Error() + "; check the address (--timestamp-url, ONEAPP_TIMESTAMP_URL) and the network"}
				}
				timestamped = true
				return tok, nil
			}
		}
		p7x, err := SignAppx(digests, plan.chain, plan.signer, stamp)
		if err != nil {
			return nil, err
		}
		// The signature is the last entry, after the data the digests cover.
		var sz zipLayout
		sz.add(zipFile{appxSignatureName, p7x})
		// Its local header sits where the central directory began.
		sigLocal := sz.body.Bytes()
		// Offsets in the signature's directory record start after the body.
		rec := append([]byte(nil), sz.central.Bytes()...)
		binary.LittleEndian.PutUint32(rec[42:], uint32(z.body.Len()))
		z.body.Write(sigLocal)
		data = z.finishSigned(rec)
	} else {
		data = z.finish(nil, 0)
	}
	file := filepath.Join(out, fmt.Sprintf("%s_%s_%s.msix", identity, version, manifestArch))
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return nil, err
	}
	res := &PackageResult{Format: "msix", File: file, Size: int64(len(data)), Package: identity, Version: version, Publisher: plan.publisher}
	switch plan.kind {
	case signCloud:
		if err := plan.signFile(ctx, file); err != nil {
			os.Remove(file)
			return nil, err
		}
		fi, _ := os.Stat(file)
		if fi != nil {
			res.Size = fi.Size()
		}
		timestamped = true // the service stamps with its own authority unless told another
	}
	res.Signed, res.Timestamped = strconv.FormatBool(signed), strconv.FormatBool(timestamped)
	switch {
	case !signed:
		res.Notes = append(res.Notes, "the package is not signed, and Windows installs only signed packages; sign it with --cert FILE.pfx (password in ONEAPP_WINDOWS_CERT_PASSWORD), --cert-thumbprint, or a cloud signing service")
	case !timestamped:
		res.Notes = append(res.Notes, "the signature is not time-stamped, so it stops being valid when the certificate expires; set --timestamp-url (ONEAPP_TIMESTAMP_URL) to an RFC 3161 service")
	}
	return res, nil
}

// finishSigned writes the zip with the signature record after the others.
func (z *zipLayout) finishSigned(sigRecord []byte) []byte {
	var out bytes.Buffer
	out.Write(z.body.Bytes())
	cdStart := out.Len()
	out.Write(z.central.Bytes())
	out.Write(sigRecord)
	cdSize := z.central.Len() + len(sigRecord)
	out.Write(zip64Tail(z.count+1, cdSize, cdStart, cdStart+cdSize))
	return out.Bytes()
}

// zip64Tail is the zip64 end-of-central-directory record, its locator and the
// classic end record with every field saturated. A signed package carries this
// form, and the signature's directory digest covers the tail as it is for the
// package without the signature entry: the digest runs from the first
// directory record through the end records.
func zip64Tail(count, cdSize, cdOffset, tailOffset int) []byte {
	le := binary.LittleEndian
	b := make([]byte, 56+20+22)
	le.PutUint32(b[0:], 0x06064b50)
	le.PutUint64(b[4:], 44)
	le.PutUint16(b[12:], 45)
	le.PutUint16(b[14:], 45)
	le.PutUint64(b[24:], uint64(count))
	le.PutUint64(b[32:], uint64(count))
	le.PutUint64(b[40:], uint64(cdSize))
	le.PutUint64(b[48:], uint64(cdOffset))
	le.PutUint32(b[56:], 0x07064b50)
	le.PutUint64(b[64:], uint64(tailOffset))
	le.PutUint32(b[72:], 1)
	le.PutUint32(b[76:], 0x06054b50)
	for i := 84; i < 96; i++ {
		b[i] = 0xff
	}
	return b
}
