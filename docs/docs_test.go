// Package docs_test keeps the documentation true: every Go, HTML, CSS and JSON
// block of a page is taken from a file under this folder, which the build
// compiles; the links resolve; and the kit reference matches the kit. After a
// change to the kit, run `go test ./docs -update`.
package docs_test

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var rewrite = flag.Bool("update", false, "rewrite kit-reference.md")

// lines drops indentation, blank lines and generate directives, so that a page
// may show a block dedented.
func lines(s string) string {
	var b strings.Builder
	b.WriteString("\n")
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "//go:generate") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

func pages(t *testing.T) []string {
	t.Helper()
	p, err := filepath.Glob("*.md")
	if err != nil || len(p) == 0 {
		t.Fatal("no pages", err)
	}
	return p
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func TestPagesShowCompiledCode(t *testing.T) {
	var sources []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch filepath.Ext(path) {
		case ".go", ".html", ".css", ".json":
			sources = append(sources, lines(read(t, path)))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The host page of the browser build imports a file that is written at
	// build time, so it is not one of this folder.
	block := regexp.MustCompile("(?ms)^```(go|html|css|json)\n(.*?)^```$")
	for _, page := range pages(t) {
		for _, m := range block.FindAllStringSubmatch(read(t, page), -1) {
			code := lines(m[2])
			if code == "\n" || strings.Contains(code, "oneapp-browser.js") {
				continue
			}
			if !slices.ContainsFunc(sources, func(s string) bool { return strings.Contains(s, code) }) {
				t.Errorf("%s: a %s block is in no file under docs:%s", page, m[1], code)
			}
		}
	}
}

func TestLinksResolve(t *testing.T) {
	link := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, page := range pages(t) {
		for _, m := range link.FindAllStringSubmatch(read(t, page), -1) {
			to, _, _ := strings.Cut(m[1], "#")
			if to == "" || strings.Contains(to, "://") {
				continue
			}
			if _, err := os.Stat(to); err != nil {
				t.Errorf("%s: broken link %s", page, m[1])
			}
		}
	}
}

// kitReference lists every component of the kit with its parameters.
func kitReference(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("../kit/*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	rows := map[string]string{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_oneui.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok || !spec.Name.IsExported() {
				return true
			}
			st, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			component := false
			var params []string
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					if s, ok := field.Type.(*ast.SelectorExpr); ok && s.Sel.Name == "Base" {
						component = true
					}
				}
				if field.Tag == nil || !strings.Contains(field.Tag.Value, `oneui:"param`) {
					continue
				}
				for _, id := range field.Names {
					params = append(params, "`"+id.Name+"`")
				}
			}
			if component {
				rows[spec.Name.Name] = strings.Join(params, ", ")
			}
			return true
		})
	}
	names := make([]string, 0, len(rows))
	for n := range rows {
		names = append(names, n)
	}
	slices.Sort(names)
	var b strings.Builder
	b.WriteString("# Kit reference\n\n")
	b.WriteString("Every component of [the kit](kit.md) and its parameters. What each parameter\n")
	b.WriteString("takes is on [pkg.go.dev](https://pkg.go.dev/recursiveai.org/go/oneapp/kit).\n\n")
	b.WriteString("| Component | Parameters |\n|---|---|\n")
	for _, n := range names {
		fmt.Fprintf(&b, "| `%s` | %s |\n", n, rows[n])
	}
	return b.String()
}

func TestKitReference(t *testing.T) {
	want := kitReference(t)
	if *rewrite {
		if err := os.WriteFile("kit-reference.md", []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if read(t, "kit-reference.md") != want {
		t.Error("kit-reference.md is out of date: run go test ./docs -update")
	}
}
