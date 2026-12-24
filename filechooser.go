package oneapp

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"mime"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/onerender"
)

// Limits on what a chosen file or folder puts in a file input, so that a large
// pick cannot exhaust memory: past them a file keeps its name and size and no
// content, and a folder stops listing.
const (
	maxChosenData  = 64 << 20
	maxFolderFiles = 10000
)

// FileChoice describes a file or folder dialog.
type FileChoice struct {
	// Title is the dialog's title; empty means "Open".
	Title string
	// Multiple lets the person choose more than one entry.
	Multiple bool
	// Folder asks for a folder instead of files.
	Folder bool
	// Save asks where to save: the path need not exist.
	Save bool
	// SuggestedName is the file name a save dialog starts with.
	SuggestedName string
	// Filters are the file types offered, in order.
	Filters []shell.FileFilter
}

type fileDialog struct {
	FileChoice
	done func(paths []string)
}

// ChooseFiles asks the person for files (or a folder) and calls done on the UI
// goroutine with the chosen paths, or with none when the dialog was dismissed
// or the system has no file dialog. A headless
// app keeps the request until the harness's native_dialog verb answers it.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (w *Window) ChooseFiles(c FileChoice, done func(paths []string)) {
	a := w.app
	if a.cfg.Headless {
		a.dialogs = append(a.dialogs, &fileDialog{c, done})
		return
	}
	go func() {
		ctx := a.life
		var paths []string
		d, err := a.desktopShell(ctx)
		if err == nil {
			dlg := shell.FileDialog{Title: c.Title, Multiple: c.Multiple, Filters: c.Filters, CurrentFilter: -1, FileName: c.SuggestedName}
			var sel shell.FileSelection
			if c.Save {
				sel, err = d.SaveFile(ctx, dlg)
			} else if c.Folder {
				sel, err = d.OpenFolder(ctx, dlg)
			} else {
				sel, err = d.OpenFile(ctx, dlg)
			}
			if err == nil {
				paths = sel.Paths
			}
		}
		a.Post(func() {
			if errors.Is(err, shell.ErrUnavailable) {
				for fn := range a.onUnavailable.All() {
					a.guard(FaultEventHandler, func() { fn(err) })
				}
			}
			done(paths)
		})
	}()
}

// watchFileInputs opens a file dialog for a click on a file input that no
// listener cancelled (HTML Standard, input type=file activation behaviour). The
// listener is on the window so that it runs after the page's own.
func (w *Window) watchFileInputs() {
	doc := w.doc
	doc.Page().AddEventListener(onerender.NodeWindow, "click", func(e *onerender.Event) {
		if e.DefaultPrevented {
			return
		}
		target := e.Target
		n := doc.Ref().Node(doc.NodeOf(target))
		if n != nil && n.Tag() == "input" && strings.EqualFold(n.Attributes()["type"], "color") {
			w.openColorDialog(doc, e)
			return
		}
		if n == nil || n.Tag() != "input" || !strings.EqualFold(n.Attributes()["type"], "file") || doc.Page().Disabled(target) {
			return
		}
		attrs := n.Attributes()
		_, multiple := attrs["multiple"]
		_, folder := attrs["webkitdirectory"]
		c := FileChoice{Multiple: multiple && !folder, Folder: folder, Filters: acceptFilters(attrs["accept"])}
		w.ChooseFiles(c, func(paths []string) {
			if w.closed || w.doc != doc {
				return
			}
			var files []onerender.File
			if len(paths) > 0 {
				if folder {
					files = folderFiles(paths[0])
				} else {
					files = chosenFiles(paths)
				}
			}
			_ = doc.Guard(func() {
				if len(files) == 0 {
					doc.Page().CancelFileChooser(target)
					return
				}
				doc.Page().SetFiles(target, files)
			})
			doc.MarkDirty()
		})
	}, onerender.ListenerOptions{})
}

// openColorDialog shows the system's colour dialog for a click on a colour
// input that no listener cancelled, where the system has one (Windows and
// macOS). Elsewhere, and headless, the page's own popup opens.
func (w *Window) openColorDialog(doc *native.Document, e *onerender.Event) {
	target := e.Target
	if w.app.cfg.Headless || !shell.ColorPickerAvailable() || doc.Page().Disabled(target) {
		return
	}
	e.PreventDefault()
	if w.pickingColor {
		return
	}
	w.pickingColor = true
	state, _ := doc.Page().State(target)
	initial := hexColor(state.Value)
	a := w.app
	// apply runs on the UI goroutine while the window still shows the page.
	apply := func(fn func(*onerender.Page, onerender.NodeID, string) bool, c color.NRGBA) {
		if w.closed || w.doc != doc {
			return
		}
		_ = doc.Guard(func() { fn(doc.Page(), target, fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)) })
		doc.MarkDirty()
	}
	// The dialog is opened from the loop's turn, not inside the event.
	a.Post(func() {
		a.Go(func(ctx context.Context) func() {
			var chosen color.NRGBA
			d, err := a.desktopShell(ctx)
			if err == nil {
				chosen, err = d.PickColor(ctx, shell.ColorPicker{Initial: initial, Parent: w.plat,
					Changed: func(c color.NRGBA) { a.Post(func() { apply((*onerender.Page).InputColor, c) }) }})
			}
			return func() {
				w.pickingColor = false
				if err == nil {
					apply((*onerender.Page).ChooseColor, chosen)
				} else if errors.Is(err, shell.ErrUnavailable) {
					for fn := range a.onUnavailable.All() {
						a.guard(FaultEventHandler, func() { fn(err) })
					}
				}
			}
		})
	})
}

// hexColor reads a colour input's "#rrggbb"; anything else is black.
func hexColor(s string) color.NRGBA {
	c := color.NRGBA{A: 0xff}
	if v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32); err == nil && len(s) == 7 {
		c.R, c.G, c.B = uint8(v>>16), uint8(v>>8), uint8(v)
	}
	return c
}

// acceptFilters turns an accept attribute into one dialog filter.
func acceptFilters(accept string) []shell.FileFilter {
	f := shell.FileFilter{Name: "Accepted files"}
	for _, t := range strings.Split(accept, ",") {
		switch t = strings.ToLower(strings.TrimSpace(t)); {
		case strings.HasPrefix(t, "."):
			f.Globs = append(f.Globs, "*"+t)
		case strings.Contains(t, "/"):
			f.MIMETypes = append(f.MIMETypes, t)
		}
	}
	if len(f.Globs) == 0 && len(f.MIMETypes) == 0 {
		return nil
	}
	return []shell.FileFilter{f}
}

func chosenFile(p string, budget *int64) (onerender.File, bool) {
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() {
		return onerender.File{}, false
	}
	typ, _, _ := strings.Cut(mime.TypeByExtension(strings.ToLower(filepath.Ext(p))), ";")
	f := onerender.File{Name: info.Name(), Type: typ, Size: info.Size(), LastModified: info.ModTime()}
	if info.Size() <= *budget {
		if data, err := os.ReadFile(p); err == nil {
			f.Data = data
			*budget -= int64(len(data))
		}
	}
	return f, true
}

func chosenFiles(paths []string) []onerender.File {
	budget := int64(maxChosenData)
	var out []onerender.File
	for _, p := range paths {
		if f, ok := chosenFile(p, &budget); ok {
			out = append(out, f)
		}
	}
	return out
}

// folderFiles lists the regular files below dir, each with its path from the
// folder's own name (File.webkitRelativePath).
func folderFiles(dir string) []onerender.File {
	budget := int64(maxChosenData)
	root := filepath.Base(dir)
	var out []onerender.File
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if f, ok := chosenFile(p, &budget); ok {
			rel, err := filepath.Rel(dir, p)
			if err == nil {
				f.RelativePath = path.Join(root, filepath.ToSlash(rel))
				out = append(out, f)
			}
		}
		if len(out) >= maxFolderFiles {
			return filepath.SkipAll
		}
		return nil
	})
	return out
}

// ReopenDocument opens a document again from the persistent address a phone
// system grants for it. A desktop grants none: keep the file's path and open
// that. It always returns an error matching shell.ErrUnavailable here.
func (a *App) ReopenDocument(address string) error {
	return &shellUnavailable{"a desktop keeps no document addresses; open the path"}
}

type shellUnavailable struct{ msg string }

func (e *shellUnavailable) Error() string { return "oneapp: " + e.msg }
func (e *shellUnavailable) Unwrap() error { return shell.ErrUnavailable }

// macDialogVerb is native_dialog for a window on macOS: whether a file panel is
// open, and its Cancel or accept button.
func (a *App) macDialogVerb(c *call) (any, error) {
	action, err := c.str("action", "status")
	if err != nil {
		return nil, err
	}
	switch action {
	case "status", "accept", "cancel":
	default:
		return nil, vErr(codeInvalid, "action must be status, accept or cancel")
	}
	open, ended := macPanel(a.currentDesktop(), action)
	if action == "status" {
		return map[string]any{"open": open}, nil
	}
	if !ended {
		return nil, vErr(codeNoMatch, "no file dialog is open")
	}
	return map[string]any{}, nil
}

// nativeDialogVerb answers the file dialogs a headless app holds.
func nativeDialogVerb() *verb {
	return &verb{name: "native_dialog", doc: "Open file dialogs (a headless app, or the system panel on macOS): status, or accept or cancel one.",
		args: []argSpec{{"action", kString, "status, cancel or accept"}, {"paths", kArr, "files or folders to accept"}, {"index", kInt, "which dialog (default the oldest)"}},
		run: func(c *call) (any, error) {
			a := c.app
			if !a.cfg.Headless && a.standShell == nil && runtime.GOOS == "darwin" {
				return a.macDialogVerb(c)
			}
			if !a.cfg.Headless && a.standShell == nil {
				return nil, vErr(codeUnavailable, "native_dialog answers a headless app's dialogs; a window shows the system's own")
			}
			action, err := c.str("action", "status")
			if err != nil {
				return nil, err
			}
			if action == "status" {
				list := []map[string]any{}
				for _, d := range a.dialogs {
					kind := "open-files"
					if d.Folder {
						kind = "open-folder"
					}
					if d.Save {
						kind = "save"
					}
					filters := []map[string]any{}
					for _, f := range d.Filters {
						filters = append(filters, map[string]any{"name": f.Name, "globs": append([]string{}, f.Globs...), "mimeTypes": append([]string{}, f.MIMETypes...)})
					}
					list = append(list, map[string]any{"kind": kind, "title": d.Title, "folder": "", "suggestedName": d.SuggestedName, "multiple": d.Multiple, "filters": filters})
				}
				for _, p := range a.standDialogs() {
					filters := []map[string]any{}
					for _, f := range p.Dialog.Filters {
						filters = append(filters, map[string]any{"name": f.Name, "globs": append([]string{}, f.Globs...), "mimeTypes": append([]string{}, f.MIMETypes...)})
					}
					list = append(list, map[string]any{"kind": p.Kind.String(), "title": p.Dialog.Title, "folder": p.Dialog.StartDir, "suggestedName": p.Dialog.FileName, "multiple": p.Dialog.Multiple, "filters": filters})
				}
				return map[string]any{"open": len(list) > 0, "dialogs": list}, nil
			}
			if action != "accept" && action != "cancel" {
				return nil, vErr(codeInvalid, "action must be status, cancel or accept")
			}
			i, err := c.intv("index", 0)
			if err != nil {
				return nil, err
			}
			// The page's own file inputs come first, then what the program
			// asked of the stand-in desktop.
			if open := len(a.dialogs) + len(a.standDialogs()); i < 0 || i >= open {
				return nil, vErr(codeNoMatch, "no such dialog (%d open)", open)
			}
			if i >= len(a.dialogs) {
				var paths []string
				if action == "accept" {
					if paths, err = c.strs("paths"); err != nil || len(paths) == 0 {
						return nil, vErr(codeInvalid, "accept needs paths")
					}
				}
				if err := a.answerStandDialog(i-len(a.dialogs), paths); err != nil {
					return nil, err
				}
				a.settle()
				return map[string]any{"done": true}, nil
			}
			d := a.dialogs[i]
			var paths []string
			if action == "accept" {
				paths, err = c.strs("paths")
				if err != nil || len(paths) == 0 || (!d.Multiple && len(paths) > 1) {
					return nil, vErr(codeInvalid, "accept needs paths, one unless the dialog takes several")
				}
				for _, p := range paths {
					info, err := os.Stat(p)
					if d.Save {
						if err == nil && info.IsDir() || !filepath.IsAbs(p) {
							return nil, vErr(codeInvalid, "%s cannot be saved to", p)
						}
						continue
					}
					if err != nil || info.IsDir() != d.Folder {
						return nil, vErr(codeInvalid, "%s is not an existing %s", p, map[bool]string{false: "file", true: "folder"}[d.Folder])
					}
				}
			}
			a.dialogs = append(a.dialogs[:i:i], a.dialogs[i+1:]...)
			d.done(paths)
			a.settle()
			return map[string]any{"done": true}, nil
		}}
}

// OnServiceUnavailable registers fn to be called on the UI goroutine when
// something the page asked for, such as a file dialog, has no system service
// to do it. The error matches shell.ErrUnavailable.
// The returned function removes it.
func (a *App) OnServiceUnavailable(fn func(error)) (remove func()) {
	return a.onUnavailable.Add(fn)
}
