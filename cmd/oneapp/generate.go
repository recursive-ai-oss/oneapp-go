package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"recursiveai.org/go/oneui/gen"
)

// cmdGenerate compiles a package's templates and stylesheets to Go, as
// `oneui generate` does, and finds the folder of each -use package through the
// Go tool so a package from another module works.
func cmdGenerate(e *env, args []string) error {
	var uses []string
	// -use may repeat: take every value after a bare "-use" or "--use".
	for i := 1; i < len(args); i++ {
		if (args[i] == "-use" || args[i] == "--use") && i+1 < len(args) {
			uses = append(uses, args[i+1])
		}
	}
	dir := "."
	for i := 1; i < len(args); i++ {
		if (args[i] == "-dir" || args[i] == "--dir") && i+1 < len(args) {
			dir = args[i+1]
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	modDir, modPath := findModule(abs)
	in := gen.Input{Files: map[string]string{}}
	if modDir != "" {
		rel, _ := filepath.Rel(modDir, abs)
		in.ImportPath = modPath
		if rel != "." {
			in.ImportPath += "/" + filepath.ToSlash(rel)
		}
	}
	if err := readSources(in.Files, abs, ""); err != nil {
		return err
	}
	for i, u := range uses {
		imp, ldir, _ := strings.Cut(u, "=")
		if ldir == "" {
			ldir, err = packageDir(abs, imp)
			if err != nil {
				return err
			}
		}
		key := "use" + string(rune('0'+i%10)) + string(rune('a'+i/10))
		if err := readSources(in.Files, ldir, key); err != nil {
			return err
		}
		in.Libraries = append(in.Libraries, gen.Library{Dir: key, ImportPath: imp})
	}
	res, err := gen.Generate(in)
	if err != nil {
		return &failError{"generate_failed", err.Error()}
	}
	if res.HasErrors() {
		var msgs []string
		for _, d := range res.Diagnostics {
			d.File = filepath.Join(dir, d.File)
			msgs = append(msgs, d.Error())
		}
		return &failError{"generate_failed", strings.Join(msgs, "\n")}
	}
	// A template that matches no component type is silently left alone by the
	// generator, which is easy to do by the case of a name.
	var unused []string
	for n := range in.Files {
		if base, ok := strings.CutSuffix(n, ".html"); ok && !strings.Contains(n, "/") {
			if _, made := res.Files[base+"_oneui.go"]; !made {
				unused = append(unused, n)
			}
		}
	}
	sort.Strings(unused)
	for _, n := range unused {
		fmt.Fprintf(e.stderr, "warning: %s: no component type is named %s (upper and lower case count), so nothing was generated for it\n",
			filepath.Join(dir, n), strings.TrimSuffix(n, ".html"))
	}
	if reg := reloadRegistration(res.Files["reload_oneui.go"], in.ImportPath); reg != nil {
		res.Files[reloadFile] = reg
	}
	names := make([]string, 0, len(res.Files))
	for n := range res.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(abs, n), res.Files[n], 0o644); err != nil {
			return err
		}
	}
	// Earlier output that is no longer produced goes away.
	ents, _ := os.ReadDir(abs)
	for _, en := range ents {
		n := en.Name()
		if _, ok := res.Files[n]; ok || en.IsDir() || !strings.HasSuffix(n, ".go") {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(abs, n)); err == nil && (n == reloadFile || bytes.HasPrefix(b, []byte(gen.GeneratedMark))) {
			os.Remove(filepath.Join(abs, n))
		}
	}
	if e.terminal {
		return nil // go generate is quiet when all is well
	}
	return printJSON(e.stdout, map[string]any{"files": names})
}

func readSources(files map[string]string, dir, prefix string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return &failError{"generate_failed", err.Error()}
	}
	for _, en := range ents {
		n := en.Name()
		if en.IsDir() || !(strings.HasSuffix(n, ".go") || strings.HasSuffix(n, ".html") || strings.HasSuffix(n, ".css")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		if strings.HasSuffix(n, ".go") && (n == reloadFile || bytes.HasPrefix(b, []byte(gen.GeneratedMark))) {
			continue
		}
		key := n
		if prefix != "" {
			key = prefix + "/" + n
		}
		files[key] = string(b)
	}
	return nil
}

// findModule returns the folder and path of the module holding dir.
func findModule(dir string) (root, path string) {
	for d := dir; ; d = filepath.Dir(d) {
		if b, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "module "); ok {
					return d, strings.Trim(strings.TrimSpace(rest), `"`)
				}
			}
			return d, ""
		}
		if filepath.Dir(d) == d {
			return "", ""
		}
	}
}

// reloadFile registers a program's components for hot reload.
const reloadFile = "reload_oneapp.go"

// componentMap finds the constructors oneui lists in its reload registration.
var componentMap = regexp.MustCompile(`(?s)\n\t\tComponents: (map\[string\]func\(\) oneui\.Component\{.*?\n\t\t\}),\n`)

// reloadRegistration writes the call that tells oneapp a program's components,
// from the reload_oneui.go of the same run. It is nil for a package that is not
// a program or has no components: oneapp reloads the program's own only.
func reloadRegistration(oneuiReload []byte, importPath string) []byte {
	m := componentMap.FindSubmatch(oneuiReload)
	if m == nil || importPath == "" || !bytes.Contains(oneuiReload, []byte("\npackage main\n")) {
		return nil
	}
	src, err := format.Source(fmt.Appendf(nil, `// Code generated by oneapp generate; DO NOT EDIT.

//go:build oneui_reload && !js

package main

import (
	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneui"
)

func init() {
	oneapp.RegisterReload(%q, %s)
}
`, importPath, m[1]))
	if err != nil {
		return nil // unreachable: the map comes from formatted Go
	}
	return src
}

// packageDir asks the Go tool for the folder of an import path, from dir.
func packageDir(dir, imp string) (string, error) {
	goBin := os.Getenv("ONEAPP_GO_TOOL")
	if goBin == "" {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "list", "-f", "{{.Dir}}", imp)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", &failError{"generate_failed", "finding " + imp + ": " + strings.TrimSpace(errb.String())}
	}
	d := strings.TrimSpace(out.String())
	if d == "" {
		return "", errors.New("go list found no folder for " + imp)
	}
	return d, nil
}
