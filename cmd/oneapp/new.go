package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"

	"recursiveai.org/go/oneapp/internal/pack"
)

//go:embed template/*
var templateFS embed.FS

var (
	projectName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	appIDShape  = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)+$`)
)

// templateFiles maps each embedded template to its place in a project.
type templateFile struct{ from, to string }

var templateFiles = []templateFile{
	{"go.mod.tmpl", "go.mod"}, {"main.go.tmpl", "main.go"},
	{"MainPage.go.tmpl", "MainPage.go"}, {"MainPage.html.tmpl", "MainPage.html"},
	{"MainPage.css.tmpl", "MainPage.css"}, {"README.md.tmpl", "README.md"}, {"gitignore.tmpl", ".gitignore"}, {"oneapp.json.tmpl", "oneapp.json"},
}

// nativeOnly keeps the desktop program's files out of the browser build, which
// has its own main.
func nativeOnly(name, text string) string {
	if name == "main.go" {
		return "//go:build !js\n\n" + text
	}
	return text
}

// toolVersion is the version of the oneapp module this tool was built from.
func toolVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; strings.HasPrefix(v, "v") {
			return v
		}
	}
	return "v0.0.0"
}

// oneuiVersion is the version of oneui this tool was built with, which is the
// one its generator writes code for.
func oneuiVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "recursiveai.org/go/oneui" && strings.HasPrefix(d.Version, "v") {
				return d.Version
			}
		}
	}
	return "v1.2.0"
}

// cmdNew writes a project: the Go form of `dotnet new oneapp`.
func cmdNew(e *env, args []string) (err error) {
	p, err := flags([]string{"force", "no-generate", "browser"}, []string{"name", "app-id", "oneapp-version"}).parse(args[1:])
	if err != nil {
		return err
	}
	if len(p.pos) > 1 {
		return usagef("usage: oneapp new [dir] [--name N] [--app-id ID] [--oneapp-version V] [--browser]")
	}
	dir := "."
	if len(p.pos) == 1 {
		dir = p.pos[0]
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	name := p.flag["name"]
	if name == "" {
		name = filepath.Base(dir)
	}
	if !projectName.MatchString(name) {
		return usagef("the name %q must start with a letter and use only letters, digits, _, . and -", name)
	}
	pkg := strings.ToLower(name)
	id := p.flag["app-id"]
	if id == "" {
		id = "dev.example." + strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, pkg)
	}
	if !appIDShape.MatchString(id) {
		return usagef("--app-id %q must be reverse-DNS, such as org.example.app", id)
	}
	version := p.flag["oneapp-version"]
	if version == "" {
		version = toolVersion()
	}
	// go.mod versions carry the "v"; accept the bare 1.2.1 people type.
	if version != "" && version[0] >= '0' && version[0] <= '9' {
		version = "v" + version
	}
	es, readErr := os.ReadDir(dir)
	if readErr == nil && len(es) > 0 && !p.set["force"] {
		return usagef("%s is not empty; use --force to write the project files over it", dir)
	}
	// A project that could not be made leaves nothing behind, unless it was
	// written over a folder that already held files.
	defer func() {
		switch {
		case err == nil:
		case errors.Is(readErr, fs.ErrNotExist):
			os.RemoveAll(dir)
		case readErr == nil && len(es) == 0:
			made, _ := os.ReadDir(dir)
			for _, m := range made {
				os.RemoveAll(filepath.Join(dir, m.Name()))
			}
		}
	}()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	sub := strings.NewReplacer("@@Name@@", name, "@@Package@@", pkg, "@@AppID@@", id, "@@Version@@", version, "@@OneUI@@", oneuiVersion(), "@@Module@@", name)
	files := templateFiles
	if p.set["browser"] {
		files = append(slices.Clone(files), templateFile{"main_js.go.tmpl", "main_js.go"}, templateFile{"index.html.tmpl", "web/index.html"})
	}
	var written []string
	for _, f := range files {
		b, err := templateFS.ReadFile("template/" + f.from)
		if err != nil {
			return err
		}
		text := sub.Replace(string(b))
		if p.set["browser"] {
			text = nativeOnly(f.to, text)
		}
		to := filepath.Join(dir, filepath.FromSlash(f.to))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, []byte(text), 0o644); err != nil {
			return err
		}
		written = append(written, f.to)
	}
	if err := writeIcon(filepath.Join(dir, "icon.png")); err != nil {
		return err
	}
	written = append(written, "icon.png")
	if !p.set["no-generate"] {
		if err := pack.ResolveModules(context.Background(), dir); err != nil {
			return err
		}
		if err := pack.Generate(context.Background(), dir); err != nil {
			return err
		}
	}
	if e.terminal {
		_, err = fmt.Fprintf(e.stdout, "created %s in %s\n\n  cd %s\n  go run .\n", name, dir, dir)
		return err
	}
	return printJSON(e.stdout, map[string]any{"dir": dir, "name": name, "appId": id, "oneappVersion": version, "files": written})
}

// writeIcon draws the starter icon: a 512 px rounded square in the kit's
// foreground colour with a lighter disc. It is a placeholder to replace.
func writeIcon(path string) error {
	const n = 512
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	dark, light := color.NRGBA{23, 23, 23, 255}, color.NRGBA{250, 250, 250, 255}
	const r = 96.0
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// Corner rounding: outside the quarter circle at each corner is transparent.
			cx, cy := float64(x), float64(y)
			dx, dy := 0.0, 0.0
			if cx < r {
				dx = r - cx
			} else if cx > n-r {
				dx = cx - (n - r)
			}
			if cy < r {
				dy = r - cy
			} else if cy > n-r {
				dy = cy - (n - r)
			}
			if dx*dx+dy*dy > r*r {
				continue
			}
			c := dark
			if ex, ey := cx-n/2, cy-n/2; ex*ex+ey*ey < 150*150 {
				c = light
			}
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
