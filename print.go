package oneapp

// Printing: the window's page laid out on paper with print styles and written
// as a PDF.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"recursiveai.org/go/onehtml"
	"recursiveai.org/go/oneplatform/keys"
	"recursiveai.org/go/oneplatform/region"
	"recursiveai.org/go/oneplatform/shell"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/pdf"
	"recursiveai.org/go/onerender/raster"
)

// Paper is a paper size in CSS pixels (96 to the inch), upright.
// Width and Height are in CSS pixels.
type Paper struct{ Width, Height float64 }

// The paper sizes.
var (
	PaperA4     = Paper{210 * 96 / 25.4, 297 * 96 / 25.4}
	PaperLetter = Paper{8.5 * 96, 11 * 96}
)

// printMargin is the margin of pages whose @page rules set none: 1 cm.
const printMargin = 96 / 2.54

// PrintOptions says how [Window.PrintPDF] lays the page out.
type PrintOptions struct {
	Paper     Paper // zero means the paper of the user's region, see DefaultPaper
	Landscape bool
	// Margin is the page margin in CSS pixels: 0 is one centimetre, a
	// negative value none.
	Margin float64
	// Title and Language (a BCP 47 tag) go in the file's metadata.
	Title, Language string
	// Untagged leaves out the structure tree that lets a reader follow the
	// document.
	Untagged bool
	// ScreenStyles lays the page out with the screen media type, so @media
	// print rules do not apply.
	ScreenStyles bool
	// Selector prints only the first matching element, with the page's styles.
	Selector string
	// OnDiagnostic is told what the PDF only approximates.
	OnDiagnostic func(PrintDiagnostic)
}

// PrintPDF writes the window's page to out as a PDF and returns the number of
// pages. The page is laid out again for the paper with the print media type, so
// @media print and @page rules apply, and what has been typed, checked or
// chosen in form controls is written as it is now. The window hears
// beforeprint before the page is taken and afterprint when the PDF is
// written. Call it from the UI goroutine.
func (w *Window) PrintPDF(ctx context.Context, out io.Writer, o PrintOptions) (pages int, err error) {
	// HTML, printing steps: handlers of beforeprint may change what is printed.
	w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "beforeprint"})
	defer w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "afterprint"})
	l, err := w.layoutPrint(ctx, o)
	if err != nil {
		return 0, err
	}
	return w.writePDF(ctx, out, o, l)
}

// printLayout is the page laid out on paper.
type printLayout struct {
	page  *onerender.Page
	paged *onerender.PagedDocument
}

func (w *Window) layoutPrint(ctx context.Context, o PrintOptions) (l printLayout, err error) {
	paper := o.paper()
	markup, live, err := w.printMarkup(o.Selector)
	if err != nil {
		return l, err
	}
	margin := o.Margin
	switch {
	case margin == 0:
		margin = printMargin
	case margin < 0:
		margin = 0
	case !(margin <= maxPrintMargin):
		return l, fmt.Errorf("%w: a margin of %g", ErrOutOfRange, margin)
	}
	doc, err := onehtml.ParseBytes([]byte(markup), onehtml.WithEncoding("utf-8"))
	if err != nil {
		return l, err
	}
	fonts, err := w.fonts()
	if err != nil {
		return l, err
	}
	resources, _ := w.loadResources()
	p := onerender.NewPage(onerender.Options{Width: paper.Width, Height: paper.Height, DevicePixelRatio: 1, Print: !o.ScreenStyles,
		Fonts: fonts, BaseURL: w.spec.BaseURL, Resources: resources})
	if err := p.LoadDocumentContext(ctx, doc); err != nil {
		return l, err
	}
	printed := doc.DocumentElement()
	if o.Selector != "" {
		for c := range doc.Body().Children() {
			printed = c
			break
		}
	}
	w.copyControls(p, live, printed)
	paged, err := p.PaginateContext(ctx, onerender.PagedOptions{Width: paper.Width, Height: paper.Height,
		Margin: [4]float64{margin, margin, margin, margin}})
	if err != nil {
		return l, err
	}
	return printLayout{p, paged}, nil
}

func (w *Window) writePDF(ctx context.Context, out io.Writer, o PrintOptions, l printLayout) (int, error) {
	wr, err := pdf.NewWriterContext(ctx, pdf.Options{BaseURL: w.spec.BaseURL, Pixels: l.page, Untagged: o.Untagged,
		Metadata: pdf.Metadata{Title: o.Title, Language: o.Language}})
	if err != nil {
		return 0, err
	}
	if err := wr.AddPaged(l.paged); err != nil {
		return 0, err
	}
	n := wr.PageCount()
	if o.OnDiagnostic != nil {
		for _, d := range wr.Diagnostics() {
			o.OnDiagnostic(PrintDiagnostic{Kind: d.Kind.String(), Message: d.Message})
		}
	}
	if _, err := wr.Finish(out); err != nil {
		return 0, err
	}
	return n, nil
}

func (o PrintOptions) paper() Paper {
	p := o.Paper
	if p == (Paper{}) {
		p = DefaultPaper()
	}
	if o.Landscape {
		p.Width, p.Height = p.Height, p.Width
	}
	return p
}

// printState is what the last print of a window did, for the print verb.
type printState struct {
	state     string // "" means none
	cancelled bool
	pages     int
	jobs      int
	opts      PrintOptions
	pdf       []byte
}

func printVerbs() []*verb {
	return []*verb{
		{name: "print", windowed: true, doc: "Prints the page. A headless app answers the print dialog itself and keeps the PDF.",
			args: []argSpec{{"action", kString, "print (default) or status"}, {"cancel", kBool, "close the dialog"}, {"paper", kString, "a4 or letter"}, {"landscape", kBool, ""}, {"path", kString, "save the PDF here"}},
			run:  func(c *call) (any, error) { return c.app.printVerb(c) }},
	}
}

func (a *App) printVerb(c *call) (any, error) {
	w := c.win
	st := &w.printed
	action, err := c.str("action", "print")
	if err != nil || (action != "print" && action != "status") {
		return nil, vErr(codeInvalid, "action must be print or status")
	}
	cancel, err := c.boolean("cancel", false)
	if err != nil {
		return nil, err
	}
	land, err := c.boolean("landscape", false)
	if err != nil {
		return nil, err
	}
	name, err := c.str("paper", "a4")
	if err != nil || (name != "a4" && name != "letter") {
		return nil, vErr(codeInvalid, "paper must be a4 or letter")
	}
	path, err := c.str("path", "")
	if err != nil {
		return nil, err
	}
	if action == "print" {
		if !a.cfg.Headless {
			return nil, vErr(codeUnavailable, "printing through the system's dialog is not supported yet; export the page with PrintPDF")
		}
		o := PrintOptions{Paper: PaperA4, Landscape: land}
		if name == "letter" {
			o.Paper = PaperLetter
		}
		if cancel {
			*st = printState{state: "done", opts: o, jobs: st.jobs, cancelled: true}
		} else if err := w.printJob(context.Background(), o); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
	}
	paper := st.opts.paper()
	res := map[string]any{"state": "none", "cancelled": st.cancelled, "pages": st.pages, "jobs": st.jobs,
		"paper": map[string]any{"widthPoints": paper.Width * 0.75, "heightPoints": paper.Height * 0.75, "landscape": st.opts.Landscape}}
	if st.state != "" {
		res["state"] = st.state
	}
	if path != "" && st.pdf != nil {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
		if err := os.WriteFile(path, st.pdf, 0o644); err != nil {
			return nil, vErr(codeInternal, "%v", err)
		}
		res["path"] = path
	}
	return res, nil
}

// maxPrintMargin keeps a margin smaller than any paper.
const maxPrintMargin = 600

// printMarkup is the document to print: the whole page, or the head and the
// first element matching selector.
func (w *Window) printMarkup(selector string) (string, onehtml.Node, error) {
	root := w.doc.HTMLDocument().DocumentElement()
	if selector == "" {
		return "<!DOCTYPE html>" + root.OuterHTML(), root, nil
	}
	n, ok := w.doc.Find(selector)
	if !ok {
		return "", onehtml.Node{}, fmt.Errorf("%w: %q", errNoElement, selector)
	}
	pid := w.doc.PageID(n)
	for el := range w.doc.HTMLDocument().Root().ElementsByTagName("*") {
		if w.doc.Page().NodeOf(el) == pid {
			return "<!DOCTYPE html><html>" + w.doc.HTMLDocument().Head().OuterHTML() + "<body>" + el.OuterHTML() + "</body></html>", el, nil
		}
	}
	return "", onehtml.Node{}, fmt.Errorf("%w: %q", errNoElement, selector)
}

// copyControls gives the form controls of the page to be printed the state the
// window's have now: what was typed, checked and chosen is not in the markup.
func (w *Window) copyControls(p *onerender.Page, live, printed onehtml.Node) {
	from, to := elements(live), elements(printed)
	if len(from) != len(to) {
		return
	}
	for i, n := range from {
		st, ok := w.doc.Page().State(w.doc.Page().NodeOf(n))
		if !ok {
			continue
		}
		id := p.NodeOf(to[i])
		typ, _ := n.Get("type")
		switch typ = strings.ToLower(typ); {
		case n.Name() == "select":
			if len(st.SelectedIndexes) <= 1 {
				p.SetSelectedIndex(id, st.SelectedIndex)
			}
		case typ == "checkbox" || typ == "radio":
			p.SetChecked(id, st.Checked)
		case n.Name() == "textarea" || n.Name() == "input" && typ != "file":
			p.SetValue(id, st.Value)
		}
	}
}

// elements lists an element and those below it in tree order.
func elements(root onehtml.Node) []onehtml.Node {
	out := []onehtml.Node{root}
	for c := range root.Children() {
		if c.IsElement() {
			out = append(out, elements(c)...)
		}
	}
	return out
}

var errNoElement = errors.New("oneapp: no element matches")

// exportVerb writes the window's page to a PDF file for the harness.
func exportVerb() *verb {
	return &verb{name: "export_pdf", windowed: true, doc: "Writes the page, or one element, as a PDF.",
		args: []argSpec{{"path", kString, "the file to write"}, {"selector", kString, "only this element"}, {"page", kString, "a4 or letter"},
			{"margin", kNum, "CSS px, 0 to 600"}, {"tagged", kBool, "default true"}, {"printStyles", kBool, "default true"}, {"title", kString, ""}},
		run: func(c *call) (any, error) {
			var o PrintOptions
			path, err := c.str("path", "")
			if err != nil || path == "" {
				return nil, vErr(codeInvalid, "export_pdf needs a path")
			}
			if o.Selector, err = c.str("selector", ""); err != nil {
				return nil, err
			}
			if o.Title, err = c.str("title", ""); err != nil {
				return nil, err
			}
			paper, err := c.str("page", "a4")
			if err != nil || paper != "a4" && paper != "letter" {
				return nil, vErr(codeInvalid, "page must be a4 or letter")
			}
			o.Paper = PaperA4 // the verb's default, whatever the region's paper is
			if paper == "letter" {
				o.Paper = PaperLetter
			}
			if c.has("margin") {
				m, err := c.num("margin", 0)
				if err != nil || !(m >= 0 && m <= maxPrintMargin) {
					return nil, vErr(codeInvalid, "margin must be 0 to 600")
				}
				if o.Margin = m; m == 0 {
					o.Margin = -1
				}
			}
			tagged, err := c.boolean("tagged", true)
			if err != nil {
				return nil, err
			}
			styles, err := c.boolean("printStyles", true)
			if err != nil {
				return nil, err
			}
			o.Untagged, o.ScreenStyles = !tagged, !styles
			diagnostics := []string{}
			o.OnDiagnostic = func(d PrintDiagnostic) { diagnostics = append(diagnostics, fmt.Sprint(d)) }
			var b bytes.Buffer
			pages, err := c.win.PrintPDF(context.Background(), &b, o)
			if errors.Is(err, errNoElement) {
				return nil, vErr(codeNoMatch, "%v", err)
			}
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, err
			}
			if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
				return nil, err
			}
			return map[string]any{"path": path, "pages": pages, "bytes": b.Len(), "diagnostics": diagnostics}, nil
		}}
}

// ErrNoPrintDialog is returned by [Window.Print] where the system's print
// dialog cannot be reached.
var ErrNoPrintDialog = fmt.Errorf("oneapp: no print dialog: %w", errors.ErrUnsupported)

// Print shows the system's print dialog and prints the page as chosen there.
// done, which may be nil, is called once on the UI goroutine with what became
// of it. Its error matches shell.ErrCanceled (package
// recursiveai.org/go/oneplatform/shell) when the person closed the dialog and
// [ErrNoPrintDialog] when there is no dialog to show. A headless app prints
// to memory on the default paper without asking.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (w *Window) Print(done func(PrintResult, error)) {
	finish := func() {
		r, err := w.print(w.app.life)
		if done != nil {
			done(r, err)
		}
	}
	if w.app.cfg.Headless {
		finish()
		return
	}
	// The dialog runs a loop of its own, so it is opened from the loop's turn
	// and not inside the caller.
	w.app.Post(func() { w.app.guard(FaultContinuation, finish) })
}

func (w *Window) print(ctx context.Context) (PrintResult, error) {
	if !w.app.cfg.Headless {
		return w.printDialog(ctx)
	}
	o := PrintOptions{Paper: DefaultPaper()}
	if err := w.printJob(ctx, o); err != nil {
		return PrintResult{}, err
	}
	return PrintResult{Pages: w.printed.pages, Paper: o.Paper}, nil
}

// printDialog asks the system's print dialog, then lays the page out for the
// paper chosen there and prints it.
func (w *Window) printDialog(ctx context.Context) (PrintResult, error) {
	d, err := w.app.desktopShell(ctx)
	if err != nil {
		return PrintResult{}, fmt.Errorf("%w: %w", ErrNoPrintDialog, err)
	}
	var parent shell.Parent
	if w.plat != nil {
		parent = w.plat
	}
	paper := DefaultPaper()
	dialog := shell.PrintDialog{Title: w.app.soundName(), Parent: parent,
		Settings: shell.PrintSettings{PaperWidth: paper.Width * pointsPerPixel, PaperHeight: paper.Height * pointsPerPixel}}
	var session *shell.PrintSession
	w.app.whileModal(ctx, func() { session, err = d.PrintDialog(ctx, dialog) })
	var unavailable *shell.UnavailableError
	switch {
	case errors.Is(err, shell.ErrCanceled):
		return PrintResult{}, shell.ErrCanceled
	case errors.As(err, &unavailable), errors.Is(err, errors.ErrUnsupported):
		return PrintResult{}, fmt.Errorf("%w: %w", ErrNoPrintDialog, err)
	case err != nil:
		return PrintResult{}, err
	}
	defer session.Close()
	if w.closed {
		return PrintResult{}, shell.ErrCanceled
	}
	return w.printChosen(ctx, session.Settings(), session.Print)
}

const pointsPerPixel = 72.0 / 96

// printChosen lays the page out as the dialog's choices ask and hands the
// document to print.
func (w *Window) printChosen(ctx context.Context, s shell.PrintSettings,
	print func(context.Context, shell.PrintDocument) (shell.PrintResult, error)) (PrintResult, error) {
	o := PrintOptions{Landscape: s.Landscape}
	if s.PaperWidth > 0 && s.PaperHeight > 0 {
		o.Paper = Paper{s.PaperWidth / pointsPerPixel, s.PaperHeight / pointsPerPixel}
	}
	// HTML, printing steps: the events surround what is printed.
	w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "beforeprint"})
	defer w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "afterprint"})
	l, err := w.layoutPrint(ctx, o)
	if err != nil {
		return PrintResult{}, err
	}
	var b bytes.Buffer
	pages, err := w.writePDF(ctx, &b, o, l)
	if err != nil {
		return PrintResult{}, err
	}
	doc := shell.PrintDocument{PDF: b.Bytes(), Pages: pages, Render: l.picture}
	var r shell.PrintResult
	w.app.whileModal(ctx, func() { r, err = print(ctx, doc) })
	if errors.Is(err, shell.ErrCanceled) {
		return PrintResult{Paper: o.paper()}, shell.ErrCanceled
	}
	if err != nil {
		return PrintResult{}, err
	}
	return PrintResult{Pages: r.Pages, Paper: o.paper()}, nil
}

// picture draws one sheet, for a printer that takes pictures.
func (l printLayout) picture(i int, dpi float64) (image.Image, error) {
	var list onerender.DisplayList
	if err := l.paged.PaintPage(&list, i, onerender.PaintOptions{}); err != nil {
		return nil, err
	}
	size, scale := l.paged.Pages[i].Size, dpi/96
	return raster.Render(&list, int(size[0]*scale+0.5), int(size[1]*scale+0.5), raster.Options{DevicePixelRatio: scale, Images: l.page})
}

// PrintDiagnostic is one note about something a PDF could not take as given.
type PrintDiagnostic struct {
	// Kind is "invalid-value", "limit-exceeded", "unsupported",
	// "missing-resource" or "missing-glyph".
	Kind, Message string
}

// String returns the kind and the message.
func (d PrintDiagnostic) String() string { return d.Kind + ": " + d.Message }

// PrintResult is what became of a print.
type PrintResult struct {
	// Pages is the number of pages sent to be printed, and Paper their size.
	Pages int
	Paper Paper
}

// OnPrintCompleted registers fn to run on the UI goroutine after a print the
// keyboard started, which has no caller to answer: err says why it failed.
// The returned function removes it.
func (w *Window) OnPrintCompleted(fn func(PrintResult, error)) (remove func()) {
	return w.onPrint.Add(fn)
}

func (w *Window) printJob(ctx context.Context, o PrintOptions) error {
	var b bytes.Buffer
	n, err := w.PrintPDF(ctx, &b, o)
	if err != nil {
		return err
	}
	w.printed = printState{state: "done", opts: o, jobs: w.printed.jobs + 1, pages: n, pdf: b.Bytes()}
	return nil
}

// printKey prints on Ctrl+P, after the page has had the key.
func (w *Window) printKey(key string, mods keys.Modifiers) {
	if (key != "p" && key != "P") || !w.PrintShortcut() || !zoomModifier(mods) {
		return
	}
	if e := w.disp.lastEvent; e != nil && e.DefaultPrevented {
		return
	}
	r, err := w.print(w.app.life)
	if err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, shell.ErrCanceled) {
		w.errs = append(w.errs, err)
	}
	for fn := range w.onPrint.All() {
		w.app.guard(FaultEventHandler, func() { fn(r, err) })
	}
}

// letterRegions are the territories whose paper is US Letter (Unicode CLDR,
// supplemental data, paperSize).
var letterRegions = []string{"BZ", "CA", "CL", "CO", "CR", "GT", "MX", "NI", "PA", "PH", "PR", "SV", "US", "VE"}

// DefaultPaper is PaperLetter where the user's region uses it and PaperA4
// elsewhere. The region is read from LC_ALL, LC_PAPER or LANG, and without one
// (a Windows or Mac app started from the shell) from the system's region
// settings; without any it is A4.
func DefaultPaper() Paper {
	for _, name := range []string{"LC_ALL", "LC_PAPER", "LANG"} {
		v := os.Getenv(name)
		if v == "" {
			continue
		}
		// POSIX: language[_territory][.codeset][@modifier].
		v, _, _ = strings.Cut(v, ".")
		v, _, _ = strings.Cut(v, "@")
		_, region, _ := strings.Cut(v, "_")
		return paperOf(region)
	}
	return paperOf(region.Current().Territory)
}

func paperOf(region string) Paper {
	if slices.Contains(letterRegions, region) {
		return PaperLetter
	}
	return PaperA4
}
