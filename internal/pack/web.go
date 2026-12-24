package pack

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"recursiveai.org/go/oneapp/browser"
)

// webFolderName is <name>-<version>-web, with the name made safe for a file
// name the way the AppImage's is.
func webFolderName(p *Project) string {
	return fileSafeName(p.Name) + "-" + p.Version + "-web"
}

// defaultPage starts the program and nothing else. A project's own page, in
// its web folder, replaces it.
const defaultPage = `<!doctype html>
<meta charset="utf-8">
<title>%s</title>
<script type="module">
  import { boot } from './oneapp-browser.js';
  await boot();
</script>
`

// packageWeb builds the program for the browser (GOOS=js GOARCH=wasm) and
// writes the static site: app.wasm, the loader, glue and wasm_exec.js the
// browser package ships, the files of the project's web folder, and a
// compressed copy of each text and wasm file for servers that serve them.
func packageWeb(ctx context.Context, p *Project, out string, res *PackageResult) error {
	folder := filepath.Join(out, webFolderName(p))
	if abs, err := filepath.Abs(folder); err == nil {
		folder = abs
	}
	// The site is built beside its final place and renamed into it, so a
	// failed build never leaves half a site behind a good one.
	stage, err := os.MkdirTemp(filepath.Dir(folder), ".web-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := Build(ctx, BuildOptions{Dir: p.Dir, Package: p.Main, Output: filepath.Join(stage, "app.wasm"), GOOS: "js", GOARCH: "wasm", Release: true}); err != nil {
		return err
	}
	var wasmExec []browser.AssetOption
	if goBin, err := GoCommand(); err == nil {
		// wasm_exec.js must come from the toolchain that built app.wasm.
		if root := goRoot(ctx, goBin); root != "" {
			for _, rel := range []string{"lib/wasm/wasm_exec.js", "misc/wasm/wasm_exec.js"} {
				if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
					wasmExec = append(wasmExec, browser.WithWasmExec(filepath.Join(root, rel)))
					break
				}
			}
		}
	}
	if err := browser.WriteAssets(stage, wasmExec...); err != nil {
		return &Error{Code: "assets_failed", Message: err.Error()}
	}
	web := p.Web
	if web == "" {
		web = "web"
	}
	if src := filepath.Join(p.Dir, web); dirExists(src) {
		if err := copyTree(src, stage); err != nil {
			return err
		}
	}
	bundled, err := p.BundledFiles()
	if err != nil {
		return err
	}
	for _, f := range bundled {
		to := filepath.Join(stage, filepath.FromSlash(f.Path))
		if _, err := os.Lstat(to); err == nil {
			return projectErr("files_conflict", "\"files\" puts a file at %s, which the web package already has; give it another dst", f.Path)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, f.Data, os.FileMode(f.Mode)); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(stage, "index.html")); err != nil {
		if err := os.WriteFile(filepath.Join(stage, "index.html"), []byte(fmt.Sprintf(defaultPage, htmlEscape(p.Name))), 0o644); err != nil {
			return err
		}
	}
	if err := compressSite(stage); err != nil {
		return err
	}
	var files int
	var size int64
	err = filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		size += info.Size()
		return nil
	})
	if err != nil {
		return err
	}
	if err := os.RemoveAll(folder); err != nil {
		return err
	}
	if err := os.Rename(stage, folder); err != nil {
		return err
	}
	_ = os.Chmod(folder, 0o755)
	res.Folder, res.Files, res.Size, res.Entry = folder, files, size, "index.html"
	res.Package = p.Name
	return nil
}

func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// maxSiteFile bounds what is copied from a project's web folder.
const maxSiteFile = 512 << 20

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil // links and devices are not part of a site
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if int64(len(b)) > maxSiteFile {
			return projectErr("file_too_large", "%s is larger than %d MiB", path, maxSiteFile>>20)
		}
		return os.WriteFile(to, b, 0o644)
	})
}

// compressed lists the extensions worth sending compressed.
var compressed = map[string]bool{".html": true, ".js": true, ".mjs": true, ".css": true, ".json": true, ".svg": true, ".wasm": true, ".txt": true, ".map": true}

// compressSite writes name.gz (gzip, RFC 1952) and name.br (Brotli, RFC 7932)
// beside each file a server would compress.
func compressSite(dir string) error {
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && compressed[strings.ToLower(filepath.Ext(path))] {
			names = append(names, path)
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, name := range names {
		b, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		var gz bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
		zw.Write(b)
		if err := zw.Close(); err != nil {
			return err
		}
		if err := os.WriteFile(name+".gz", gz.Bytes(), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(name+".br", brotliStore(b), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// goRoot asks the go command for GOROOT; empty when it cannot say.
func goRoot(ctx context.Context, goBin string) string {
	out, err := exec.CommandContext(ctx, goBin, "env", "GOROOT").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
