//go:build oneapp_debug

package oneapp

import (
	"context"
	"encoding/json"

	"errors"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/pack"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/gen"
	"recursiveai.org/go/oneui/reload"
)

// reloader watches a package's component sources and applies a saved
// template or stylesheet to the running windows.
//
// A template that uses only what the build has is rebuilt in place by
// oneui's reload package, keeping state, focus and typed text. A stylesheet
// is compiled the way `oneui generate` compiles it, so its scope matches the
// compiled one, and replaces the sheet in every window. Anything that needs
// new code (a Go file, a new or deleted file, a template that uses something
// the build lacks) cannot be applied by this process: it is reported as
// restartNeeded, for the tool that builds and starts the app again.
type reloader struct {
	app  *App
	src  reloadSource
	dir  string
	stop chan struct{}

	mu         sync.Mutex        // serialises scans and guards the state below
	base       map[string]string // file text the running program reflects
	tried      map[string]string // file text last looked at, applied or not
	gen        int
	observed   int // generation the last reload call reported
	pending    bool
	last       map[string]any
	changed    chan struct{} // closed and replaced when gen changes
	restarting bool
}

// reloadFile is what `oneapp generate` adds to oneui's output.
const reloadFile = "reload_oneapp.go"

var reloadFiles = map[string]bool{".html": true, ".css": true, ".go": true}

// startReload begins watching when the build and the options allow it.
func (a *App) startReload() {
	src := registeredReload
	if src == nil || os.Getenv("ONEAPP_RELOAD") == "0" || !reload.Available() {
		return
	}
	dir := os.Getenv("ONEAPP_SOURCES")
	if dir == "" {
		return
	}
	r := &reloader{app: a, src: *src, dir: dir, stop: make(chan struct{}), changed: make(chan struct{})}
	waitForPrevious()
	if st := os.Getenv("ONEAPP_RELOAD_STATE"); st != "" {
		// This process is the restart of an earlier one: carry its counter and
		// outcome, so a client sees "restarted" as the last reload.
		var prev struct {
			Generation int            `json:"generation"`
			Last       map[string]any `json:"last"`
		}
		if json.Unmarshal([]byte(st), &prev) == nil {
			r.gen, r.observed, r.last = prev.Generation, prev.Generation, prev.Last
		}
		os.Unsetenv("ONEAPP_RELOAD_STATE")
	}
	texts, err := r.read()
	if err != nil {
		return // the sources are not here (an app copied away from them): nothing to watch
	}
	if !hasTemplate(src.components, texts) {
		return // the folder is not the one these components were built from
	}
	r.base, r.tried = texts, copyTexts(texts)
	a.reloader = r
	go r.watch()
}

// hasTemplate reports whether the sources hold the template of one of the
// components, or there are none to look for. Not every component has one: some
// are written in Go alone.
func hasTemplate(components map[string]func() oneui.Component, texts map[string]string) bool {
	for name := range components {
		if _, ok := texts[name+".html"]; ok {
			return true
		}
	}
	return len(components) == 0
}

// waitForPrevious waits (up to a minute) for the process this one replaces to
// end, so a single-instance app and the harness files are free.
func waitForPrevious() {
	v := os.Getenv("ONEAPP_RELOAD_WAIT_PID")
	if v == "" {
		return
	}
	os.Unsetenv("ONEAPP_RELOAD_WAIT_PID")
	pid, err := strconv.Atoi(v)
	if err != nil || pid <= 0 {
		return
	}
	waitForExit(pid, time.Minute)
}

func (a *App) stopReload() {
	if r := a.reloader; r != nil {
		close(r.stop)
		a.reloader = nil
	}
}

func copyTexts(m map[string]string) map[string]string {
	o := make(map[string]string, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

// read returns the text of the package's sources by file name. Files in
// subfolders and dot-files are not the package's.
func (r *reloader) read() (map[string]string, error) {
	es, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || !reloadFiles[filepath.Ext(n)] || strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(r.dir, n))
		if err != nil {
			continue // saved over while we looked: the next scan sees it
		}
		out[n] = string(b)
	}
	return out, nil
}

func (r *reloader) watch() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
			r.scan()
		}
	}
}

// scan looks for saved changes and applies them, recording one reload.
func (r *reloader) scan() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now, err := r.read()
	if err != nil {
		return
	}
	var files []string
	for n, t := range now {
		if old, ok := r.tried[n]; !ok || old != t {
			files = append(files, n)
		}
	}
	for n := range r.tried {
		if _, ok := now[n]; !ok {
			files = append(files, n)
		}
	}
	if len(files) == 0 {
		return
	}
	sort.Strings(files)
	start := time.Now()
	res := r.apply(files, now)
	res["files"] = files
	res["milliseconds"] = time.Since(start).Milliseconds()
	for _, n := range files {
		if t, ok := now[n]; ok {
			r.tried[n] = t
		} else {
			delete(r.tried, n)
		}
	}
	r.gen++
	r.last = res
	close(r.changed)
	r.changed = make(chan struct{})
}

// apply runs on the scanning goroutine and hands the work that touches the
// windows to the UI goroutine. now is the current text of every source file.
func (r *reloader) apply(files []string, now map[string]string) map[string]any {
	res := map[string]any{"result": "unchanged", "sheets": []string{}, "diagnostics": []map[string]any{}}
	var diags []map[string]any
	var sheets []string
	restart, failed, applied := false, false, false
	addDiag := func(d gen.Diagnostic) {
		diags = append(diags, map[string]any{"severity": "error", "id": d.ID, "file": d.File, "line": d.Line, "column": d.Col, "message": d.Msg})
	}
	_ = r.app.Do(context.Background(), func() {
		for _, n := range files {
			text, exists := now[n]
			name := strings.TrimSuffix(n, filepath.Ext(n))
			mk := r.src.components[name]
			switch filepath.Ext(n) {
			case ".html":
				if !exists || mk == nil || r.base[n] == "" {
					restart = true
					continue
				}
				out, err := reload.Template(mk(), text)
				switch {
				case err != nil:
					failed = true
					diags = append(diags, map[string]any{"severity": "error", "file": n, "message": err.Error()})
				case out.Status == reload.Rejected:
					failed = true
					for _, d := range out.Diagnostics {
						addDiag(d)
					}
				case out.Status == reload.NeedsRebuild:
					if ds := r.check(now); len(ds) > 0 {
						failed = true
						for _, d := range ds {
							addDiag(d)
						}
					} else {
						restart = true
					}
				default:
					applied = true
					r.base[n] = text
				}
			case ".css":
				if !exists || mk == nil || r.base[n] == "" {
					restart = true
					continue
				}
				// The compiled sheet is scoped by the package's import path; a
				// reloaded template is built by an interpreter that scopes by
				// the Go type's package path ("main" for a program). Keep both
				// in step.
				paths := []string{r.src.importPath}
				if t := reflect.TypeOf(mk()); t != nil {
					for t.Kind() == reflect.Pointer {
						t = t.Elem()
					}
					if pp := t.PkgPath(); pp != "" && pp != r.src.importPath {
						paths = append(paths, pp)
					}
				}
				changedAny, bad := false, false
				for _, ip := range paths {
					key, css, ds := r.compileSheet(name, text, ip, now)
					if len(ds) > 0 {
						failed, bad = true, true
						for _, d := range ds {
							addDiag(d)
						}
						break
					}
					for _, w := range r.app.windows {
						if w.closed {
							continue
						}
						if cur, ok := w.doc.SheetText(key); ok && cur == css {
							continue
						}
						if err := w.doc.ReplaceStyleSheet(key, css); err == nil {
							if _, shown := w.doc.SheetText(key); shown {
								changedAny = true
								sheets = append(sheets, key)
							}
							w.invalid = true
						}
					}
				}
				if bad {
					continue
				}
				r.base[n] = text
				if changedAny {
					applied = true
				}
			default:
				restart = true // Go code, or a file that is new or gone
			}
		}
		if applied {
			r.app.Invalidate()
		}
	})
	if restart && !failed {
		if err := r.restart(res, &diags); err != nil {
			failed = true
		} else {
			restart = false
			res["result"] = "restarted"
		}
	}
	switch {
	case failed:
		res["result"] = "failed"
	case restart:
		res["result"] = "restartNeeded"
	case applied:
		if res["result"] != "restarted" {
			res["result"] = "applied"
		}
	}
	r.pending = restart
	if len(diags) > 0 {
		res["diagnostics"] = diags
	}
	if len(sheets) > 0 {
		res["sheets"] = sheets
	}
	return res
}

var sheetCall = regexp.MustCompile("AddStyleSheet\\(\"(oneui-[0-9a-f]+)\", (\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`)\\)")

// compileSheet compiles one component's stylesheet with the generator, as a
// package of that component alone, and returns the sheet's key and scoped
// text. The scope derives from the import path and the component name, so it
// equals the compiled one. The stub template has no content, and the Go side
// is the component's own declaration read from its source file.
func (r *reloader) compileSheet(name, css, importPath string, now map[string]string) (key, text string, diags []gen.Diagnostic) {
	pkg := "main"
	for n, t := range now {
		if strings.HasSuffix(n, ".go") {
			if i := strings.Index("\n"+t, "\npackage "); i >= 0 {
				if f := strings.Fields(t[i+len("package "):]); len(f) > 0 {
					pkg = f[0]
					break
				}
			}
		}
	}
	files := map[string]string{
		name + ".css":  css,
		name + ".html": "<div></div>",
		"stub.go":      "package " + pkg + "\n\nimport \"recursiveai.org/go/oneui\"\n\ntype " + name + " struct {\n\toneui.Base\n}\n",
	}
	out, err := gen.Generate(gen.Input{ImportPath: importPath, Files: files})
	if err != nil {
		return "", "", []gen.Diagnostic{{File: name + ".css", Msg: err.Error()}}
	}
	if out.HasErrors() {
		return "", "", out.Diagnostics
	}
	for _, b := range out.Files {
		if m := sheetCall.FindSubmatch(b); m != nil {
			if s, err := strconv.Unquote(string(m[2])); err == nil {
				return string(m[1]), s, nil
			}
		}
	}
	return "", "", []gen.Diagnostic{{File: name + ".css", Msg: "the stylesheet produced no scoped sheet"}}
}

// reloadVerb answers the reload verb: the state, or with wait the state once
// the next reload has finished.
func (a *App) reloadVerb(c *call) (any, error) {
	r := a.reloader
	wait, _ := c.boolean("wait", false)
	if r == nil {
		if wait {
			return nil, vErr(codeUnavailable, "hot reload is off in this run")
		}
		return map[string]any{"enabled": false, "generation": 0, "pending": false, "last": nil}, nil
	}
	timeout, err := c.intv("timeoutMs", 60000)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	since := r.observed
	r.mu.Unlock()
	if c.has("since") {
		since, _ = c.intv("since", since)
	}
	if wait {
		// Look now, so a save made an instant ago is not waited for a tick.
		r.scan()
		deadline := time.After(time.Duration(timeout) * time.Millisecond)
		for {
			r.mu.Lock()
			g, ch := r.gen, r.changed
			r.mu.Unlock()
			if g > since {
				break
			}
			select {
			case <-ch:
			case <-deadline:
				return r.state(), nil
			}
		}
	}
	return r.state(), nil
}

func (r *reloader) state() map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.observed = r.gen
	return map[string]any{"enabled": true, "generation": r.gen, "pending": r.pending, "last": r.last}
}

var _ oneui.Component // the Components map is of oneui components

// check generates the whole package from the saved sources, as `oneui
// generate` does, and returns what it reports. It needs the source folders of
// the libraries the templates use; without them it reports nothing.
func (r *reloader) check(now map[string]string) []gen.Diagnostic {
	libs := map[string]string{}
	for _, kv := range strings.Split(os.Getenv("ONEAPP_LIBRARIES"), ",") {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			libs[k] = v
		}
	}
	in := gen.Input{ImportPath: r.src.importPath, Files: map[string]string{}}
	read := func(dir, prefix string) bool {
		es, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		for _, e := range es {
			n := e.Name()
			if e.IsDir() || !reloadFiles[filepath.Ext(n)] || n == reloadFile {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, n))
			if err != nil || (filepath.Ext(n) == ".go" && strings.HasPrefix(string(b), gen.GeneratedMark)) {
				continue
			}
			if prefix != "" {
				n = prefix + "/" + n
			}
			in.Files[n] = string(b)
		}
		return true
	}
	if !read(r.dir, "") {
		return nil
	}
	paths := make([]string, 0, len(libs))
	for p := range libs {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for i, p := range paths {
		key := "use" + strconv.Itoa(i)
		if !read(libs[p], key) {
			return nil
		}
		in.Libraries = append(in.Libraries, gen.Library{Dir: key, ImportPath: p})
	}
	out, err := gen.Generate(in)
	if err != nil {
		return []gen.Diagnostic{{Msg: err.Error()}}
	}
	return out.Diagnostics
}

// restart builds the program again and starts it as a new process, which takes
// over once this one ends. The harness is closed first, so the new process
// writes its own discovery file at the same place without this one's exit
// removing it. A failed build leaves the app running and is reported with its
// compiler output.
func (r *reloader) restart(res map[string]any, diags *[]map[string]any) error {
	fail := func(msg string) error {
		*diags = append(*diags, map[string]any{"severity": "error", "file": r.dir, "message": msg})
		res["diagnostics"] = *diags
		return errors.New(msg)
	}
	dir, err := os.MkdirTemp("", "oneapp-reload-")
	if err != nil {
		return fail(err.Error())
	}
	exe := filepath.Join(dir, pack.ExeName("app"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := pack.Rebuild(ctx, r.dir, exe); err != nil {
		os.RemoveAll(dir)
		var pe *pack.Error
		if errors.As(err, &pe) {
			return fail(pe.Message)
		}
		return fail(err.Error())
	}
	// The outcome the new process reports as its last reload.
	last := map[string]any{"result": "restarted", "files": res["files"], "sheets": []string{}, "diagnostics": []map[string]any{}}
	state, _ := json.Marshal(map[string]any{"generation": r.gen + 1, "last": last})
	r.restarting = true
	if r.app.srv != nil {
		r.app.srv.Close()
		r.app.srv = nil
	}
	if _, err := pack.Respawn(exe, os.Args[1:], []string{"ONEAPP_RELOAD_STATE=" + string(state)}, os.Getpid()); err != nil {
		r.restarting = false
		return fail(err.Error())
	}
	r.app.Quit()
	return nil
}
