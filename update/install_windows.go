//go:build windows

package update

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/manifest"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

// installFolder updates a per-user installation: the archive's files take the
// place of the installed ones and the version Apps & features lists follows.
func installFolder(exe, appID, version, from string, f *manifest.File) error {
	dir := filepath.Dir(exe)
	if err := replaceFolder(dir, filepath.Base(exe), from, f); err != nil {
		return err
	}
	key := `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\` + appID
	if exec.Command("reg", "query", key).Run() == nil {
		// A stale version in the list does not undo an installed update.
		_ = exec.Command("reg", "add", key, "/v", "DisplayVersion", "/t", "REG_SZ", "/d", version, "/f").Run()
	}
	return nil
}

// installPackage hands the MSIX package to Windows. Registering it ends every
// process of the package, so the work runs in a PowerShell started through WMI,
// which belongs to no package, and it starts the new version itself. A package
// Windows refuses leaves this program running and is reported.
func installPackage(exe, from string, f *manifest.File) error {
	fail := func(err error) error { return fmt.Errorf("%w: %w", ErrInstall, err) }
	family := packageFamily(exe)
	if family == "" {
		return fail(errors.New("the program's package name cannot be read from its path"))
	}
	// Not under AppData, which Windows redirects for a packaged program.
	home, err := os.UserHomeDir()
	if err != nil {
		return fail(err)
	}
	work, err := os.MkdirTemp(home, ".oneapp-update-")
	if err != nil {
		return fail(err)
	}
	pkg := filepath.Join(work, "update.msix")
	if err := privateCopy(pkg, from, f); err != nil {
		os.RemoveAll(work)
		return fail(err)
	}
	result := filepath.Join(work, "result")
	worker := `$ErrorActionPreference = 'Stop'
try {
  Add-AppxPackage -Path ` + quotePS(pkg) + ` -ForceApplicationShutdown
  Set-Content -LiteralPath ` + quotePS(result) + ` -Value 'ok'
  Start-Process explorer.exe ` + quotePS(`shell:AppsFolder\`+family+`!App`) + `
  Start-Sleep -Seconds 5
  Remove-Item -Recurse -Force -LiteralPath ` + quotePS(work) + `
} catch {
  Set-Content -LiteralPath ` + quotePS(result) + ` -Value $_.Exception.Message
}
`
	line := "powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -WindowStyle Hidden -EncodedCommand " + encodePS(worker)
	start := "$r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{CommandLine=" + quotePS(line) + "}; exit $r.ReturnValue"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", start)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if text, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(work)
		return fail(fmt.Errorf("starting the installer: %v: %s", err, long(string(text))))
	}
	for end := time.Now().Add(5 * time.Minute); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		b, err := os.ReadFile(result)
		if errors.Is(err, fs.ErrNotExist) || err == nil && len(strings.TrimSpace(string(b))) == 0 {
			continue
		}
		if err != nil {
			continue // still being written
		}
		if text := strings.TrimSpace(string(b)); text != "ok" {
			os.RemoveAll(work)
			return fail(errors.New(long(text)))
		}
		return nil
	}
	return fail(errors.New("the package installer did not finish"))
}

func quotePS(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// encodePS is -EncodedCommand's form: base64 of UTF-16LE (powershell.exe /?).
func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// long keeps enough of an installer's message to carry its error code.
func long(s string) string {
	if len(s) > 600 {
		return s[:600] + "..."
	}
	return s
}
