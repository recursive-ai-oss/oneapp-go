//go:build !(js && wasm)

package browser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAssets(t *testing.T) {
	dir := t.TempDir()
	exec := filepath.Join(dir, "src.js")
	if err := os.WriteFile(exec, []byte("// wasm_exec"), 0o644); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "site")
	if err := WriteAssets(site, WithWasmExec(exec)); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"oneapp-browser.js": "export async function boot",
		"oneapp-glue.js":    "globalThis.oneappBrowser",
		"oneui-browser.js":  "oneuiBrowser",
		"wasm_exec.js":      "// wasm_exec",
	} {
		b, err := os.ReadFile(filepath.Join(site, name))
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s: %v, contains %q: %v", name, err, want, strings.Contains(string(b), want))
		}
	}
}

func TestWriteAssetsMissingWasmExec(t *testing.T) {
	if err := WriteAssets(t.TempDir(), WithWasmExec("/nonexistent/wasm_exec.js")); err == nil {
		t.Fatal("a missing wasm_exec.js was accepted")
	}
}

func FuzzParamText(f *testing.F) {
	for _, s := range []string{"", "0", "-1", "1e400", ".5", "NaN", "0x10", "٣", strings.Repeat("9", 400)} {
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, text string, present bool) {
		_ = parseBool(text, present)
		_ = parseInt32(text, present)
		d := parseDouble(text, present)
		if d != d {
			t.Fatal("NaN escaped")
		}
	})
}

func FuzzValidTag(f *testing.F) {
	for _, s := range []string{"x-a", "", "a-\xff", "é-a", "a-" + strings.Repeat("b", 1000)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { _ = validTag(s) })
}
