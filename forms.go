package oneapp

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"recursiveai.org/go/oneui/changeset"
	"time"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
)

// FormSubmission is a form a page submitted and did not cancel.
type FormSubmission struct {
	// Form is the form element, and Submitter the button that submitted it, 0
	// for a submission without one.
	Form, Submitter changeset.NodeID
	// Action is the action attribute (the submitter's formaction wins) as
	// written; Method is "get" or "post"; Enctype and Target are as written,
	// with the submitter's form-prefixed attributes taking precedence.
	Action, Method, Enctype, Target string
	// Entries is the entry list, in the page's order.
	Entries []FormEntry
}

// FormEntry is one name and value of a submitted form.
type FormEntry struct {
	// Name is the name of the control that gave the entry.
	Name string
	// Value is the value of an entry that is not a file.
	Value string
	// File is the file of a file input's entry, nil for the others. An input
	// with no file gives one entry with an empty file name.
	File *FormFile
}

// FormFile is a file in a submitted form.
type FormFile struct {
	// Name is the file's name without its folder, and Type its media type, ""
	// when unknown.
	Name, Type string
	// Size is its length in bytes.
	Size int64
	// LastModified is when it last changed, zero when unknown.
	LastModified time.Time
	// RelativePath is the path within a picked folder, "" for a single file.
	RelativePath string

	open func() (io.ReadCloser, error)
}

// Open opens the file's content. The caller closes it.
func (f *FormFile) Open() (io.ReadCloser, error) {
	if f.open == nil {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}
	return f.open()
}

func formSubmission(d *native.Document, s onerender.FormSubmission) FormSubmission {
	out := FormSubmission{Form: d.NodeOf(s.Form), Submitter: d.NodeOf(s.Submitter),
		Action: s.Action, Method: s.Method, Enctype: s.Enctype, Target: s.Target}
	for _, e := range s.Entries {
		entry := FormEntry{Name: e.Name, Value: e.Value}
		if f := e.File; f != nil {
			entry.File = &FormFile{Name: f.Name, Type: f.Type, Size: f.Size, LastModified: f.LastModified,
				RelativePath: f.RelativePath, open: f.Reader}
		}
		out.Entries = append(out.Entries, entry)
	}
	return out
}

// WithFormSubmit calls fn on the UI goroutine when a form is submitted and the
// page did not cancel the event. An app page does not navigate, so this is
// where the entries go.
func WithFormSubmit(fn func(*Window, FormSubmission)) WindowOption {
	return windowOption(func(c *config) { c.windows.onSubmit = fn })
}

func (w *Window) watchForms() {
	fn := w.spec.windows.onSubmit
	if fn == nil {
		return
	}
	doc := w.doc
	doc.Page().SetSubmitHandler(func(s onerender.FormSubmission) {
		w.app.guard(FaultEventHandler, func() { fn(w, formSubmission(doc, s)) })
	})
}

// ChangeRejected is a change a window's page refused for its size; see
// [MaxValueLength].
type ChangeRejected struct {
	// Kind is the kind of the refused change and Node the element it was for.
	Kind changeset.Kind
	Node changeset.NodeID
	// Name is the attribute, property or style name, empty for text.
	Name   string
	Length int
	// Limit names the limit that was passed.
	Limit string
}

// Error describes the refusal.
func (r *ChangeRejected) Error() string {
	s := "oneapp: " + r.Kind.String()
	if r.Name != "" {
		s += " " + r.Name
	}
	return fmt.Sprintf("%s of %d bytes is over %s and was not applied", s, r.Length, r.Limit)
}

// WithChangeRejected calls fn on the UI goroutine for each change refused,
// those of a window's first render included.
func WithChangeRejected(fn func(*Window, *ChangeRejected)) WindowOption {
	return windowOption(func(c *config) { c.windows.onRejected = fn })
}

// OnChangeRejected registers fn to hear of refused changes. Call it on the UI
// goroutine.
// The returned function removes it.
func (a *App) OnChangeRejected(fn func(*Window, *ChangeRejected)) (remove func()) {
	return a.onRejected.Add(fn)
}

func (w *Window) rejected(r *ChangeRejected) {
	// One line for each node and name, so a value set every frame does not flood.
	key := fmt.Sprintf("%s %d %s", w.ID(), r.Node, r.Name)
	if w.app.warned == nil {
		w.app.warned = map[string]bool{}
	}
	if !w.app.warned[key] && len(w.app.warned) < 1000 {
		w.app.warned[key] = true
		fmt.Fprintln(os.Stderr, r.Error())
	}
	if fn := w.spec.windows.onRejected; fn != nil {
		w.app.guard(FaultEventHandler, func() { fn(w, r) })
	}
	for fn := range w.app.onRejected.All() {
		w.app.guard(FaultEventHandler, func() { fn(w, r) })
	}
}
