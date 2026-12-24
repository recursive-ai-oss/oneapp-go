package pack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Finding is one tool or facility Doctor looked for.
type Finding struct {
	// Target is "desktop", "package" or "browser"; Needed is "build", "run" or "package".
	Target, Needed, Name string
	Found, Required      bool
	Detail, Install      string
}

// Doctor looks at what this machine has for building, running and packaging.
// Only the Go tool is required; everything else widens what works.
func Doctor() []Finding {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	gof := Finding{Target: "desktop", Needed: "build", Name: "Go", Required: true, Install: "https://go.dev/dl"}
	root := ""
	if bin, err := GoCommand(); err == nil {
		if out, err := exec.CommandContext(ctx, bin, "env", "GOVERSION").Output(); err == nil {
			gof.Found, gof.Detail = true, strings.TrimSpace(string(out))
			root = goRoot(ctx, bin)
		}
	}
	out := []Finding{gof}
	tool := func(target, needed, name, install string) {
		f := Finding{Target: target, Needed: needed, Name: name, Install: install}
		if p, err := exec.LookPath(name); err == nil {
			f.Found, f.Detail = true, p
		}
		out = append(out, f)
	}
	env := func(name, install string, vars ...string) {
		f := Finding{Target: "desktop", Needed: "run", Name: name, Install: install}
		for _, v := range vars {
			if os.Getenv(v) != "" {
				f.Found, f.Detail = true, v
				break
			}
		}
		out = append(out, f)
	}
	switch runtime.GOOS {
	case "linux":
		env("display server", "run inside a Wayland or X11 session, or use --headless", "WAYLAND_DISPLAY", "DISPLAY")
		env("session bus", "needed for the tray, notifications and file dialogs", "DBUS_SESSION_BUS_ADDRESS")
		tool("package", "package", "update-desktop-database", "sudo apt install desktop-file-utils")
		tool("package", "package", "update-mime-database", "sudo apt install shared-mime-info")
	case "windows":
		tool("package", "package", "signtool", "only for cloud signing: install the Windows SDK")
	case "darwin":
		tool("package", "package", "codesign", "xcode-select --install")
		tool("package", "package", "xcrun", "xcode-select --install")
	}
	wasm := Finding{Target: "browser", Needed: "build", Name: "wasm_exec.js", Install: "reinstall Go; it ships the file"}
	for _, rel := range []string{"lib/wasm/wasm_exec.js", "misc/wasm/wasm_exec.js"} {
		if _, err := os.Stat(filepath.Join(root, rel)); root != "" && err == nil {
			wasm.Found, wasm.Detail = true, filepath.Join(root, rel)
			break
		}
	}
	return append(out, wasm)
}
