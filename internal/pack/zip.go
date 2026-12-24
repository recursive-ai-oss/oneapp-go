package pack

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
)

// packageZip writes a Windows program and its bundled files as a zip archive:
// the form a per-user installation updates itself from.
func packageZip(ctx context.Context, p *Project, o PackageOptions) (*PackageResult, error) {
	if !strings.HasPrefix(o.RID, "win-") {
		return nil, &Error{Code: "unknown_rid", Message: "--format zip is the Windows per-user form; name --rid win-x64 or win-arm64", Usage: true}
	}
	arch, err := goArch("linux-" + strings.TrimPrefix(o.RID, "win-"))
	if err != nil {
		return nil, err
	}
	work, err := os.MkdirTemp("", "oneapp-package-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	name := msixExeName(p)
	bo := BuildOptions{Dir: p.Dir, Package: p.Main, Output: filepath.Join(work, name), GOOS: "windows", GOARCH: arch, Release: !o.Debug, GUI: true, Ldflags: p.stamp()}
	if o.Debug {
		bo.Tags = []string{"oneapp_debug"}
	}
	if err := Build(ctx, bo); err != nil {
		return nil, err
	}
	exe, err := os.ReadFile(bo.Output)
	if err != nil {
		return nil, err
	}
	bundled, err := p.BundledFiles(name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(path string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Deflate, Modified: Epoch()})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := add(name, exe); err != nil {
		return nil, err
	}
	for _, f := range bundled {
		if err := add(f.Path, f.Data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	out := o.Output
	if out == "" {
		out = "."
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, err
	}
	file, err := filepath.Abs(filepath.Join(out, p.PackageName+"_"+p.Version+"_"+o.RID+".zip"))
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		return nil, err
	}
	return &PackageResult{Format: "zip", Package: p.PackageName, Version: p.Version, File: file, Size: int64(buf.Len())}, nil
}
