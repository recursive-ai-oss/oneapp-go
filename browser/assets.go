package browser

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	oneuibrowser "recursiveai.org/go/oneui/browser"
)

// glue is the page half of this package. It needs oneui-browser.js loaded first
// and defines globalThis.oneappBrowser.
//
//go:embed oneapp-glue.js
var glue string

// loader is oneapp-browser.js, the ES module a page imports to start the
// program.
//
//go:embed oneapp-browser.js
var loader string

// AssetOption configures [WriteAssets].
type AssetOption func(*assetConfig)

type assetConfig struct{ wasmExec string }

// WithWasmExec names the wasm_exec.js to copy. The default is the one of the
// Go distribution this program runs from (GOROOT, else the go command on PATH). It must come from
// the toolchain that builds the WebAssembly program: the two change together.
func WithWasmExec(path string) AssetOption { return func(c *assetConfig) { c.wasmExec = path } }

// WriteAssets writes the files a page needs next to the built program into
// dir, creating it: oneapp-browser.js, oneapp-glue.js, oneui-browser.js and
// wasm_exec.js. Together with the program (go build -o dir/app.wasm, with
// GOOS=js GOARCH=wasm) and a page that imports oneapp-browser.js, dir is a
// static site for any file server; a server should send .wasm as
// application/wasm, though the loader copes with one that does not.
func WriteAssets(dir string, opts ...AssetOption) error {
	var cfg assetConfig
	for _, o := range opts {
		o(&cfg)
	}
	exec := cfg.wasmExec
	if exec == "" {
		var err error
		if exec, err = findWasmExec(); err != nil {
			return err
		}
	}
	execJS, err := os.ReadFile(exec)
	if err != nil {
		return fmt.Errorf("browser: reading wasm_exec.js: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"oneapp-browser.js", []byte(loader)},
		{"oneapp-glue.js", []byte(glue)},
		{"oneui-browser.js", []byte(oneuibrowser.Glue())},
		{"wasm_exec.js", execJS},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// findWasmExec looks for wasm_exec.js in the Go distribution: lib/wasm since
// Go 1.24, misc/wasm before. The distribution is the one GOROOT names, else
// the one whose go command comes first on PATH: the toolchain that builds the
// program is the one the file has to match.
func findWasmExec() (string, error) {
	var roots []string
	if r := os.Getenv("GOROOT"); r != "" {
		roots = append(roots, r)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, name := range []string{"go", "go.exe"} {
			if p, err := filepath.EvalSymlinks(filepath.Join(dir, name)); err == nil {
				roots = append(roots, filepath.Dir(filepath.Dir(p)))
			}
		}
	}
	for _, root := range roots {
		for _, rel := range []string{"lib/wasm/wasm_exec.js", "misc/wasm/wasm_exec.js"} {
			p := filepath.Join(root, filepath.FromSlash(rel))
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("browser: wasm_exec.js not found in GOROOT or beside the go command on PATH; pass WithWasmExec")
}
