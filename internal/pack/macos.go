package pack

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// MacOptions are the settings only a macOS bundle or disk image reads. Each
// signing and notary setting comes from, first found wins: its field (a command
// line flag), an environment variable, the project file, the per-user signing
// file.
type MacOptions struct {
	// DMG also writes a disk image; DMGOut names it (and implies DMG).
	DMG    bool
	DMGOut string
	// Identity is the codesign identity; empty or "-" signs ad hoc.
	Identity string
	// Entitlements is a property list given to codesign.
	Entitlements string
	// NotaryKey, NotaryKeyID and NotaryIssuer are an App Store Connect API key.
	NotaryKey, NotaryKeyID, NotaryIssuer string
	// NoNotarize ignores the notary settings.
	NoNotarize bool
}

// adHoc is codesign's name for a signature with no certificate.
const adHoc = "-"

// macPlan is the resolved signing settings.
type macPlan struct {
	identity, entitlements string
}

// planMac resolves the signing settings and refuses, before anything is built,
// settings that could not work.
func planMac(p *Project, o MacOptions) (*macPlan, error) {
	file, fileDir, err := readSigningFile()
	if err != nil {
		return nil, err
	}
	first := func(v ...string) string {
		for _, s := range v {
			if s != "" {
				return s
			}
		}
		return ""
	}
	// A key file named in the signing file is relative to that file.
	fileKey := file.NotaryKey
	if fileKey != "" && !filepath.IsAbs(fileKey) && fileDir != "" {
		fileKey = filepath.Join(fileDir, fileKey)
	}
	plan := &macPlan{
		identity:     first(o.Identity, os.Getenv("ONEAPP_SIGN_IDENTITY"), p.SignIdentity, file.Identity, adHoc),
		entitlements: o.Entitlements,
	}
	if plan.entitlements != "" {
		if plan.entitlements, err = filepath.Abs(plan.entitlements); err != nil {
			return nil, err
		}
		if _, err := os.Stat(plan.entitlements); err != nil {
			return nil, &Error{Code: "entitlements_missing", Message: "the entitlements file " + o.Entitlements + " does not exist", Usage: true}
		}
	}
	if o.NoNotarize {
		return plan, nil
	}
	key := first(o.NotaryKey, os.Getenv("ONEAPP_NOTARY_KEY"), fileKey)
	id := first(o.NotaryKeyID, os.Getenv("ONEAPP_NOTARY_KEY_ID"), file.NotaryKeyID)
	issuer := first(o.NotaryIssuer, os.Getenv("ONEAPP_NOTARY_ISSUER"), file.NotaryIssue)
	if key == "" && id == "" && issuer == "" {
		return plan, nil
	}
	var missing []string
	if key == "" {
		missing = append(missing, "the key file (--notary-key, ONEAPP_NOTARY_KEY)")
	}
	if id == "" {
		missing = append(missing, "the key id (--notary-key-id, ONEAPP_NOTARY_KEY_ID)")
	}
	if issuer == "" {
		missing = append(missing, "the issuer id (--notary-issuer, ONEAPP_NOTARY_ISSUER)")
	}
	if len(missing) > 0 {
		return nil, &Error{Code: "notary_incomplete", Message: "notarization needs a key file, a key id and an issuer id; missing: " + strings.Join(missing, ", "), Usage: true}
	}
	if plan.identity == adHoc {
		return nil, &Error{Code: "notary_needs_identity", Message: "notarization needs a Developer ID identity (--identity or ONEAPP_SIGN_IDENTITY); --no-notarize skips it", Usage: true}
	}
	if _, err := os.Stat(key); err != nil {
		return nil, &Error{Code: "notary_key_missing", Message: "the notary key file " + key + " does not exist", Usage: true}
	}
	return nil, &Error{Code: "notarize_unsupported", Message: "oneapp does not submit to the notary service; pass --no-notarize and notarize the signed image with xcrun notarytool", Usage: true}
}

// bundleName is the file name of the program's bundle without ".app".
func bundleName(p *Project) (string, error) {
	n := strings.TrimSpace(strings.NewReplacer("/", "-", ":", "-").Replace(p.Name))
	if n == "" || strings.HasPrefix(n, ".") {
		return "", projectErr("invalid_name", "name %q cannot be a file name; fix \"name\" in %s", p.Name, File)
	}
	return n, nil
}

// buildBundle builds the project's program and puts a signed <Name>.app in
// prefix, replacing an earlier bundle of the same application only.
func buildBundle(ctx context.Context, p *Project, plan *macPlan, prefix, goarch string, debug bool) (bundle, exe string, err error) {
	name, err := bundleName(p)
	if err != nil {
		return "", "", err
	}
	bundle = filepath.Join(prefix, name+".app")
	if _, err := os.Lstat(bundle); err == nil {
		if id := bundleID(bundle); id != p.ID {
			return "", "", &Error{Code: "bundle_conflict", Message: bundle + " belongs to another application (" + strconv.Quote(id) + "); move it away or choose another --prefix", Usage: true}
		}
	}
	icon, err := p.LoadIcon()
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(prefix, 0o755); err != nil {
		return "", "", err
	}
	// Built beside its destination and moved there when it is signed, so a
	// failure leaves an installed copy as it was.
	work, err := os.MkdirTemp(prefix, ".oneapp-bundle-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	app := filepath.Join(work, name+".app")
	macos := filepath.Join(app, "Contents", "MacOS")
	resources := filepath.Join(app, "Contents", "Resources")
	for _, d := range []string{macos, resources} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", "", err
		}
	}
	opts := BuildOptions{Dir: p.Dir, Package: p.Main, Output: filepath.Join(macos, p.PackageName), GOOS: "darwin", GOARCH: goarch, Release: !debug, Ldflags: p.stamp()}
	if debug {
		opts.Tags = []string{"oneapp_debug"}
	}
	if err := Build(ctx, opts); err != nil {
		return "", "", err
	}
	bundled, err := p.BundledFiles(p.PackageName)
	if err != nil {
		return "", "", err
	}
	nested := []string{}
	for _, f := range bundled {
		to := filepath.Join(macos, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return "", "", err
		}
		if err := os.WriteFile(to, f.Data, os.FileMode(f.Mode)); err != nil {
			return "", "", err
		}
		nested = append(nested, to)
	}
	iconName := ""
	if icon != nil && !icon.SVG {
		f, err := os.Open(icon.Path)
		if err != nil {
			return "", "", err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return "", "", projectErr("icon_invalid", "icon %s is not a PNG file: %v", p.Icon, err)
		}
		data, err := encodeICNS(img)
		if err != nil {
			return "", "", err
		}
		iconName = "AppIcon"
		if err := os.WriteFile(filepath.Join(resources, "AppIcon.icns"), data, 0o644); err != nil {
			return "", "", err
		}
	}
	if err := p.checkUTIs(); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), infoPlist(p, iconName), 0o644); err != nil {
		return "", "", err
	}
	// codesign wants every file beside the program signed before the bundle.
	for _, f := range nested {
		if err := codesign(ctx, plan, f, ""); err != nil {
			return "", "", err
		}
	}
	if err := codesign(ctx, plan, app, plan.entitlements); err != nil {
		return "", "", err
	}
	if out, err := run(ctx, "codesign", "--verify", "--deep", "--strict", app); err != nil {
		return "", "", &Error{Code: "sign_failed", Message: "the signed bundle does not verify: " + out}
	}
	if err := os.RemoveAll(bundle); err != nil {
		return "", "", err
	}
	if err := os.Rename(app, bundle); err != nil {
		return "", "", err
	}
	return bundle, filepath.Join(bundle, "Contents", "MacOS", p.PackageName), nil
}

// codesign signs one file or bundle. A certificate signature takes the
// hardened runtime and a secure timestamp, which notarization requires.
func codesign(ctx context.Context, plan *macPlan, path, entitlements string) error {
	args := []string{"--force", "--sign", plan.identity}
	if plan.identity != adHoc {
		args = append(args, "--options", "runtime", "--timestamp")
	}
	if entitlements != "" {
		args = append(args, "--entitlements", entitlements)
	}
	out, err := run(ctx, "codesign", append(args, path)...)
	if err != nil {
		return &Error{Code: "sign_failed", Message: "codesign with identity " + strconv.Quote(plan.identity) + " failed: " + out}
	}
	return nil
}

// run starts a system tool and returns what it printed.
func run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	text := clip(out.String(), 4000)
	if err != nil && text == "" {
		text = err.Error()
	}
	return text, err
}

// buildDMG writes a compressed disk image holding the bundle and a link to
// /Applications (hdiutil(1), UDZO).
func buildDMG(ctx context.Context, plan *macPlan, bundle, volume, out string) error {
	stage, err := os.MkdirTemp("", "oneapp-dmg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	// ditto keeps everything the signature covers.
	if text, err := run(ctx, "ditto", bundle, filepath.Join(stage, filepath.Base(bundle))); err != nil {
		return &Error{Code: "dmg_failed", Message: "copying the bundle: " + text}
	}
	if err := os.Symlink("/Applications", filepath.Join(stage, "Applications")); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if text, err := run(ctx, "hdiutil", "create", "-ov", "-volname", volume, "-srcfolder", stage, "-format", "UDZO", out); err != nil {
		return &Error{Code: "dmg_failed", Message: "hdiutil create: " + text}
	}
	if plan.identity != adHoc {
		return codesign(ctx, plan, out, "")
	}
	return nil
}

// infoPlist is the bundle's Info.plist (Apple's Information Property List).
func infoPlist(p *Project, icon string) []byte {
	var b bytes.Buffer
	b.WriteString(xml.Header)
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\">\n<dict>\n")
	str := func(k, v string) {
		b.WriteString("\t<key>" + k + "</key>\n\t<string>")
		_ = xml.EscapeText(&b, []byte(v))
		b.WriteString("</string>\n")
	}
	str("CFBundleIdentifier", p.ID)
	str("CFBundleName", p.Name)
	str("CFBundleDisplayName", p.Name)
	str("CFBundleExecutable", p.PackageName)
	str("CFBundlePackageType", "APPL")
	str("CFBundleInfoDictionaryVersion", "6.0")
	str("CFBundleShortVersionString", p.Version)
	str("CFBundleVersion", p.Version)
	str("LSMinimumSystemVersion", "11.0")
	str("NSPrincipalClass", "NSApplication")
	if icon != "" {
		str("CFBundleIconFile", icon)
	}
	if p.LocationUsage != "" {
		str("NSLocationUsageDescription", p.LocationUsage)
		str("NSLocationWhenInUseUsageDescription", p.LocationUsage)
	}
	if p.CameraUsage != "" {
		str("NSCameraUsageDescription", p.CameraUsage)
	}
	if p.MicrophoneUsage != "" {
		str("NSMicrophoneUsageDescription", p.MicrophoneUsage)
	}
	writePlistDocuments(&b, p)
	if len(p.URLSchemes) > 0 {
		b.WriteString("\t<key>CFBundleURLTypes</key>\n\t<array>\n\t<dict>\n")
		str("CFBundleURLName", p.ID)
		b.WriteString("\t<key>CFBundleURLSchemes</key>\n\t<array>\n")
		for _, s := range p.URLSchemes {
			b.WriteString("\t<string>")
			_ = xml.EscapeText(&b, []byte(s))
			b.WriteString("</string>\n")
		}
		b.WriteString("\t</array>\n\t</dict>\n\t</array>\n")
	}
	b.WriteString("\t<key>NSHighResolutionCapable</key>\n\t<true/>\n</dict>\n</plist>\n")
	return b.Bytes()
}

// maxPlist bounds an Info.plist read back.
const maxPlist = 1 << 20

// bundleID returns CFBundleIdentifier of the bundle's XML Info.plist, or "".
func bundleID(bundle string) string {
	f, err := os.Open(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	defer f.Close()
	return plistID(f)
}

// plistID reads the identifier from an XML property list, "" when it has none
// or is not one.
func plistID(r io.Reader) string {
	d := xml.NewDecoder(io.LimitReader(r, maxPlist))
	depth, key, wanted := 0, false, false
	for {
		t, err := d.Token()
		if err != nil {
			return ""
		}
		switch t := t.(type) {
		case xml.StartElement:
			depth++
			// plist > dict > key, string
			if depth == 3 && (t.Name.Local == "key" || t.Name.Local == "string") {
				var v string
				if err := d.DecodeElement(&v, &t); err != nil {
					return ""
				}
				depth--
				key = t.Name.Local == "key"
				if !key && wanted {
					return v
				}
				wanted = key && v == "CFBundleIdentifier"
			}
		case xml.EndElement:
			depth--
		}
	}
}

// encodeICNS writes an icon image file of PNG entries, one per icon-set size up
// to the source's own (an icns file is "icns", its length, then entries of a
// four-letter type, a length and the data).
func encodeICNS(src image.Image) ([]byte, error) {
	in := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(in, in.Rect, src, src.Bounds().Min, draw.Src)
	side := max(in.Rect.Dx(), in.Rect.Dy())
	var body bytes.Buffer
	for i, e := range []struct {
		kind string
		px   int
	}{
		{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
		{"ic11", 32}, {"ic12", 64}, {"ic13", 256}, {"ic14", 512},
	} {
		if i > 0 && e.px > side {
			continue
		}
		var b bytes.Buffer
		if err := png.Encode(&b, resample(in, e.px)); err != nil {
			return nil, err
		}
		body.WriteString(e.kind)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+b.Len()))
		body.Write(b.Bytes())
	}
	out := []byte("icns")
	out = binary.BigEndian.AppendUint32(out, uint32(8+body.Len()))
	return append(out, body.Bytes()...), nil
}

// resample scales img to n x n, averaging the source pixels under each target
// pixel, weighted by their alpha.
func resample(img *image.NRGBA, n int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, n, n))
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	for y := range n {
		y0 := y * sh / n
		y1 := max((y+1)*sh/n, y0+1)
		for x := range n {
			x0 := x * sw / n
			x1 := max((x+1)*sw/n, x0+1)
			var r, g, b, a, count int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					p := img.Pix[yy*img.Stride+xx*4:]
					al := int(p[3])
					r, g, b, a = r+int(p[0])*al, g+int(p[1])*al, b+int(p[2])*al, a+al
					count++
				}
			}
			o := out.Pix[y*out.Stride+x*4:]
			if a > 0 {
				o[0], o[1], o[2] = byte(r/a), byte(g/a), byte(b/a)
			}
			o[3] = byte(a / count)
		}
	}
	return out
}

// installMac builds the bundle into ~/Applications (or the prefix) and, when
// asked, a disk image beside it.
func installMac(ctx context.Context, o InstallOptions) (*InstallResult, error) {
	p, err := Load(o.Dir)
	if err != nil {
		return nil, err
	}
	plan, err := planMac(p, o.Mac)
	if err != nil {
		return nil, err
	}
	prefix, err := macPrefix(o.Prefix)
	if err != nil {
		return nil, err
	}
	bundle, exe, err := buildBundle(ctx, p, plan, prefix, hostArch(), o.Debug)
	if err != nil {
		return nil, err
	}
	res := &InstallResult{ID: p.ID, AppID: p.ID, Version: p.Version, Program: exe, Exec: exe, Bundle: bundle, Signed: plan.identity, DMG: new(string)}
	if plan.identity == adHoc {
		res.Signed = "ad-hoc"
	}
	if o.Mac.DMG || o.Mac.DMGOut != "" {
		out := o.Mac.DMGOut
		if out == "" {
			out = strings.TrimSuffix(bundle, ".app") + ".dmg"
		}
		if out, err = filepath.Abs(out); err != nil {
			return nil, err
		}
		if err := buildDMG(ctx, plan, bundle, strings.TrimSuffix(filepath.Base(bundle), ".app"), out); err != nil {
			return nil, err
		}
		*res.DMG = out
	}
	return res, nil
}

func macPrefix(prefix string) (string, error) {
	if prefix == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		prefix = filepath.Join(home, "Applications")
	}
	return filepath.Abs(prefix)
}

// uninstallMac removes every bundle in prefix whose identifier is id.
func uninstallMac(id, prefix string) (*UninstallResult, error) {
	if !idPattern.MatchString(id) {
		return nil, &Error{Code: "invalid_id", Message: "give the application id, such as org.example.app", Usage: true}
	}
	prefix, err := macPrefix(prefix)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(prefix)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	res := &UninstallResult{ID: id}
	for _, e := range entries {
		path := filepath.Join(prefix, e.Name())
		if !e.IsDir() || !strings.HasSuffix(e.Name(), ".app") || bundleID(path) != id {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return nil, err
		}
		res.Removed = append(res.Removed, path)
	}
	if len(res.Removed) == 0 {
		return nil, &Error{Code: "not_installed", Message: id + " is not installed in " + prefix}
	}
	return res, nil
}

// packageMac writes <Name>.app (format "app"), <Name>.dmg ("dmg") or the
// archive an installed bundle updates from ("zip") into the output folder. It
// needs macOS: codesign, hdiutil and ditto exist only there.
func packageMac(ctx context.Context, o PackageOptions, p *Project) (*PackageResult, error) {
	if goosNow != "darwin" {
		return nil, &Error{Code: "unsupported_host", Message: "--format " + o.Format + " needs macOS, which has codesign and hdiutil", Usage: true}
	}
	arch := hostArch()
	switch o.RID {
	case "":
	case "osx-arm64":
		arch = "arm64"
	default:
		return nil, &Error{Code: "invalid_rid", Message: "rid " + o.RID + " is not supported for a macOS package; use osx-arm64", Usage: true}
	}
	plan, err := planMac(p, o.Mac)
	if err != nil {
		return nil, err
	}
	out := o.Output
	if out == "" {
		out = "."
	}
	if out, err = filepath.Abs(out); err != nil {
		return nil, err
	}
	res := &PackageResult{Format: o.Format, Package: p.Name, Version: p.Version}
	if o.Format == "app" {
		res.File, _, err = buildBundle(ctx, p, plan, out, arch, o.Debug)
		return res, err
	}
	work, err := os.MkdirTemp("", "oneapp-package-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	bundle, _, err := buildBundle(ctx, p, plan, work, arch, o.Debug)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(filepath.Base(bundle), ".app")
	res.File = filepath.Join(out, name+"."+o.Format)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	if o.Format == "dmg" {
		err = buildDMG(ctx, plan, bundle, name, res.File)
	} else if text, derr := run(ctx, "ditto", "-c", "-k", "--keepParent", bundle, res.File); derr != nil {
		err = &Error{Code: "zip_failed", Message: "ditto: " + text}
	}
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(res.File)
	if err != nil {
		return nil, err
	}
	res.Size = st.Size()
	return res, nil
}
