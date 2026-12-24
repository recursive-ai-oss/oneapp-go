package pack

import (
	"bytes"
	"context"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Installing on Windows, for the current user and without administrator
// rights. With a certificate configured the program is installed as a signed
// MSIX package (Add-AppxPackage): a Start menu entry, an entry in Settings >
// Apps, its own identity and clean removal. Without one the files go to
// %LOCALAPPDATA%\Programs\<id>, with a Start menu shortcut and an uninstall
// entry in HKCU, which is what a classic per-user installer writes.

// installWindows is Install on Windows.
func installWindows(ctx context.Context, o InstallOptions) (*InstallResult, error) {
	p, err := Load(o.Dir)
	if err != nil {
		return nil, err
	}
	if !o.Unpackaged {
		plan, err := planSigning(p, o.Signing, "windows")
		if err != nil {
			return nil, err
		}
		if plan.kind != signNone {
			return installMSIX(ctx, o, p)
		}
	}
	return installUnpackaged(ctx, o, p)
}

func windowsRID() string {
	if runtime.GOARCH == "arm64" {
		return "win-arm64"
	}
	return "win-x64"
}

func installMSIX(ctx context.Context, o InstallOptions, p *Project) (*InstallResult, error) {
	work, err := os.MkdirTemp("", "oneapp-install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	res, err := Package(ctx, PackageOptions{Dir: p.Dir, Format: "msix", Output: work, RID: windowsRID(), Debug: o.Debug, Signing: o.Signing})
	if err != nil {
		return nil, err
	}
	script := `$ErrorActionPreference = 'Stop'
try { Add-AppxPackage -Path ` + psQuote(res.File) + ` -ForceApplicationShutdown } catch { $_.Exception.Message; if ($_.Exception.HResult) { 'HRESULT=0x{0:X8}' -f $_.Exception.HResult }; exit 1 }
`
	stdout, stderr, code, err := powerShell(ctx, script)
	if err != nil {
		return nil, &Error{Code: "powershell_missing", Message: "Windows PowerShell could not be started: " + err.Error()}
	}
	if code != 0 {
		return nil, &Error{Code: "msix_install_failed", Message: "Add-AppxPackage failed: " + clip(stripCLIXML(stdout+" "+stderr), 1500) + installHint(stdout+stderr)}
	}
	return &InstallResult{ID: p.ID, Version: res.Version, Format: "msix", Package: res.Package, Publisher: res.Publisher, Signed: res.Signed, Program: res.Package}, nil
}

// installHint says what to do about the failures people meet most.
func installHint(text string) string {
	switch {
	case strings.Contains(text, "0x800B0109"), strings.Contains(text, "0x800B010A"), strings.Contains(text, "0x800B0100"):
		return "; the signing certificate is not trusted on this computer: add it to the computer's Trusted People store (certlm.msc, or Import-Certificate -CertStoreLocation Cert:\\LocalMachine\\TrustedPeople as an administrator); a certificate from a certificate authority is trusted already"
	case strings.Contains(text, "0x80070005"):
		return "; access denied: install from the user's own desktop session (a remote shell has no right to install packages)"
	}
	return ""
}

// icoWithPNG wraps a PNG in an ICO file (Windows Vista and later read PNG
// images inside an icon).
func icoWithPNG(data []byte, w, h int) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	hdr := make([]byte, 22)
	le.PutUint16(hdr[2:], 1) // an icon file
	le.PutUint16(hdr[4:], 1) // one image
	if w < 256 {
		hdr[6] = byte(w) // zero means 256
	}
	if h < 256 {
		hdr[7] = byte(h)
	}
	le.PutUint16(hdr[10:], 1)
	le.PutUint16(hdr[12:], 32)
	le.PutUint32(hdr[14:], uint32(len(data)))
	le.PutUint32(hdr[18:], 22)
	b.Write(hdr)
	b.Write(data)
	return b.Bytes()
}

const unpackagedRegistry = `HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\`

func installUnpackaged(ctx context.Context, o InstallOptions, p *Project) (*InstallResult, error) {
	local := os.Getenv("LOCALAPPDATA")
	apps := os.Getenv("APPDATA")
	if local == "" || apps == "" {
		return nil, &Error{Code: "no_profile", Message: "LOCALAPPDATA and APPDATA are not set; run this from the user's own session"}
	}
	prefix := o.Prefix
	if prefix == "" {
		prefix = filepath.Join(local, "Programs")
	}
	dir, err := filepath.Abs(filepath.Join(prefix, p.ID))
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "oneapp-install-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	bo := BuildOptions{Dir: p.Dir, Package: p.Main, Output: filepath.Join(work, "app.exe"), GOOS: "windows", GOARCH: hostArch(), Release: !o.Debug, GUI: true, Ldflags: p.stamp()}
	if o.Debug {
		bo.Tags = []string{"oneapp_debug"}
	}
	if err := Build(ctx, bo); err != nil {
		return nil, err
	}
	exeBytes, err := os.ReadFile(bo.Output)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	exe := filepath.Join(dir, msixExeName(p))
	if err := replaceFile(exe, exeBytes, 0o755); err != nil {
		return nil, err
	}
	bundled, err := p.BundledFiles(msixExeName(p))
	if err != nil {
		return nil, err
	}
	for _, f := range bundled {
		dst := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := replaceFile(dst, f.Data, 0o644); err != nil {
			return nil, err
		}
	}
	ico := ""
	if icon, err := p.LoadIcon(); err == nil && icon != nil && !icon.SVG {
		if raw, err := os.ReadFile(icon.Path); err == nil {
			if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
				if b, err := scalePNG(img, min(256, max(img.Bounds().Dx(), img.Bounds().Dy()))); err == nil {
					ico = filepath.Join(dir, p.ID+".ico")
					size := min(256, max(img.Bounds().Dx(), img.Bounds().Dy()))
					if err := os.WriteFile(ico, icoWithPNG(b, size, size), 0o644); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	// The shortcut is named after the display name, spaces kept; characters a
	// file name cannot hold become underscores.
	shortcut := filepath.Join(apps, "Microsoft", "Windows", "Start Menu", "Programs",
		strings.NewReplacer(`\`, "_", "/", "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_").Replace(p.Name)+".lnk")
	uninstall := filepath.Join(dir, "uninstall.ps1")
	script := "$ErrorActionPreference = 'Stop'\r\n" +
		"Remove-Item -ErrorAction SilentlyContinue " + psQuote(shortcut) + "\r\n" +
		"Remove-Item -ErrorAction SilentlyContinue -Recurse " + psQuote(unpackagedRegistry+p.ID) + "\r\n" +
		schemeRemoval(p.ID) +
		"$d = " + psQuote(dir) + "\r\n" +
		"Start-Process -WindowStyle Hidden powershell.exe -ArgumentList '-NoProfile','-Command',(\"Start-Sleep 1; Remove-Item -Recurse -Force -ErrorAction SilentlyContinue '\" + $d + \"'\")\r\n"
	if err := os.WriteFile(uninstall, []byte(script), 0o644); err != nil {
		return nil, err
	}
	setup := `$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force -Path ` + psQuote(filepath.Dir(shortcut)) + ` | Out-Null
$s = (New-Object -ComObject WScript.Shell).CreateShortcut(` + psQuote(shortcut) + `)
$s.TargetPath = ` + psQuote(exe) + `
$s.WorkingDirectory = ` + psQuote(dir) + `
$s.Description = ` + psQuote(p.Comment) + `
`
	if ico != "" {
		setup += "$s.IconLocation = " + psQuote(ico) + "\r\n"
	}
	setup += `$s.Save()
$k = ` + psQuote(unpackagedRegistry+p.ID) + `
New-Item -Force -Path $k | Out-Null
Set-ItemProperty -Path $k -Name DisplayName -Value ` + psQuote(p.Name) + `
Set-ItemProperty -Path $k -Name DisplayVersion -Value ` + psQuote(p.Version) + `
Set-ItemProperty -Path $k -Name InstallLocation -Value ` + psQuote(dir) + `
Set-ItemProperty -Path $k -Name UninstallString -Value ('powershell.exe -NoProfile -ExecutionPolicy Bypass -File "' + ` + psQuote(uninstall) + ` + '"')
Set-ItemProperty -Path $k -Name NoModify -Value 1 -Type DWord
Set-ItemProperty -Path $k -Name NoRepair -Value 1 -Type DWord
`
	setup += schemeSetup(p.ID, exe, p.URLSchemes) + documentSetup(p.ID, exe, p.DocumentTypes)
	if ico != "" {
		setup += "Set-ItemProperty -Path $k -Name DisplayIcon -Value " + psQuote(ico) + "\r\n"
	}
	if _, stderr, code, err := powerShell(ctx, setup); err != nil || code != 0 {
		return nil, &Error{Code: "install_failed", Message: "making the Start menu entry failed: " + clip(stderr, 800)}
	}
	return &InstallResult{ID: p.ID, Version: p.Version, Format: "unpackaged", Program: exe, Entry: shortcut, Icon: ico}, nil
}

// uninstallWindows removes the package and the unpackaged install of an id,
// whichever exist; removing what is not there is not an error.
func uninstallWindows(ctx context.Context, id string) (*UninstallResult, error) {
	identity, err := msixIdentity(id)
	if err != nil {
		return nil, err
	}
	local, apps := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	dir := filepath.Join(local, "Programs", id)
	script := `$ErrorActionPreference = 'Stop'
$r = @()
$pk = Get-AppxPackage -Name ` + psQuote(identity) + `
if ($pk) { $pk | Remove-AppxPackage; $r += 'package ' + $pk.PackageFullName }
$k = ` + psQuote(unpackagedRegistry+id) + `
if (Test-Path $k) { $name = (Get-ItemProperty $k).DisplayName; Remove-Item -Recurse -Force $k; $r += 'registry ' + $k; if ($name) { $lnk = Join-Path ` + psQuote(filepath.Join(apps, "Microsoft", "Windows", "Start Menu", "Programs")) + ` ($name + '.lnk'); if (Test-Path $lnk) { Remove-Item -Force $lnk; $r += $lnk } } }
` + schemeRemoval(id) + documentRemoval(id) + `if (Test-Path ` + psQuote(dir) + `) { Remove-Item -Recurse -Force ` + psQuote(dir) + `; $r += ` + psQuote(dir) + ` }
$r
`
	stdout, stderr, code, err := powerShell(ctx, script)
	if err != nil || code != 0 {
		return nil, &Error{Code: "uninstall_failed", Message: "removing " + id + " failed: " + clip(strings.TrimSpace(stdout+" "+stderr), 800)}
	}
	res := &UninstallResult{ID: id, Removed: []string{}}
	for _, l := range strings.Split(strings.ReplaceAll(stdout, "\r", ""), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			res.Removed = append(res.Removed, l)
		}
	}
	return res, nil
}

// stripCLIXML drops the serialized progress records PowerShell appends to its
// error stream (they start at "#< CLIXML") and keeps the readable message.
func stripCLIXML(s string) string {
	if i := strings.Index(s, "#< CLIXML"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// schemeSetup registers the program as the handler of its URL schemes for this
// user (Microsoft, "Registering an Application to a URI Scheme"). Each key is
// marked with the application id, so removal takes only what is its own.
func schemeSetup(id, exe string, schemes []string) string {
	var b strings.Builder
	for _, s := range schemes {
		key := `HKCU:\Software\Classes\` + s
		b.WriteString("New-Item -Force -Path " + psQuote(key+`\shell\open\command`) + " | Out-Null\r\n" +
			"Set-ItemProperty -Path " + psQuote(key) + " -Name '(default)' -Value " + psQuote("URL:"+s) + "\r\n" +
			"Set-ItemProperty -Path " + psQuote(key) + " -Name 'URL Protocol' -Value ''\r\n" +
			"Set-ItemProperty -Path " + psQuote(key) + " -Name 'OneAppInstall' -Value " + psQuote(id) + "\r\n" +
			"Set-ItemProperty -Path " + psQuote(key+`\shell\open\command`) + " -Name '(default)' -Value " + psQuote(`"`+exe+`" "%1"`) + "\r\n")
	}
	return b.String()
}

// schemeRemoval deletes the scheme keys marked with the application id.
func schemeRemoval(id string) string {
	return `Get-ChildItem 'HKCU:\Software\Classes' -ErrorAction SilentlyContinue | Where-Object { $_.GetValue('OneAppInstall') -eq ` + psQuote(id) + ` } | Remove-Item -Recurse -Force` + "\r\n"
}
