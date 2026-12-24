package oneapp

import (
	"bytes"
	"container/list"
	"fmt"
	"html"
	"image"
	"image/color"
	"math"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"recursiveai.org/go/onerender"
)

// DocumentViewer reads documents that are not HTML, so that iframe, object and
// embed elements can show their pages. Package pdfembed has one for PDF.
type DocumentViewer interface {
	// OpenDocument reads a document. An error means it is not one the viewer
	// can show, and the element stays as it would be without a viewer.
	OpenDocument(data []byte) (ViewedDocument, error)
}

// ViewedDocument is an opened document. It is used on the UI goroutine.
type ViewedDocument interface {
	// PageCount is the number of pages to show.
	PageCount() int
	// PageSize is the size in pixels of the picture RenderPage makes of page i,
	// from 0.
	PageSize(i int) (image.Point, error)
	// PixelRatio is how many of those pixels make one CSS pixel: a page shows
	// at its size divided by this.
	PixelRatio() float64
	// RenderPage draws page i. It is called when the page comes into view and
	// again if the picture was dropped to save memory.
	RenderPage(i int) (*image.NRGBA, error)
}

// WithDocumentViewer shows the documents v can read inside iframe, object and
// embed elements: the pages one under the other, each at most as wide as the
// element, which scrolls them. An address ending in #page=N opens at page N.
//
// Files are read only from the folder of the page's base address (see
// WithBaseURL) and the folders under it, and from the app's resource folder.
// Other addresses are read through WithDocumentSource. Pages are pictures: their
// text cannot be selected and their links do nothing.
func WithDocumentViewer(v DocumentViewer) WindowOption {
	return windowOption(func(c *config) { c.Viewer = v })
}

// WithDocumentSource supplies the bytes of viewed documents: it is asked first
// about every address a frame names, on the UI goroutine, and answering false
// leaves the address to the rule of WithDocumentViewer. This is how an app lets
// a page show a file from elsewhere, or a document it downloaded.
func WithDocumentSource(fn func(address string) ([]byte, bool)) WindowOption {
	return windowOption(func(c *config) { c.DocumentSource = fn })
}

const (
	maxViewedDocuments = 64        // open for one page
	maxViewedData      = 256 << 20 // bytes of the documents held open
	maxViewedPages     = 10000     // of one document
	maxViewedCache     = 128 << 20 // bytes of rendered pages per window
	viewedScheme       = "oneapp-page:"
	viewedImage        = uint64(1) << 63 // marks the image handle of a page
)

type viewedDocument struct {
	address string
	doc     ViewedDocument
	html    string
	sizes   []image.Point
}

type viewedPage struct {
	handle uint64
	img    *image.NRGBA // nil when the page could not be drawn
}

// viewedDocuments is a window's opened documents and its rendered pages, the
// most recently drawn first.
type viewedDocuments struct {
	docs  []*viewedDocument
	pages *list.List
	at    map[uint64]*list.Element
	bytes int // of the rendered pages
	data  int // of the documents
}

// withoutDocuments keeps PDF files from the page's image loading: a PDF can
// also be decoded as a picture of its first page, and an element with a picture
// shows that instead of asking for a document.
func withoutDocuments(load func(string) ([]byte, bool)) func(string) ([]byte, bool) {
	return func(address string) ([]byte, bool) {
		b, ok := load(address)
		if ok && bytes.HasPrefix(b, []byte("%PDF-")) {
			return nil, false
		}
		return b, ok
	}
}

// viewDocuments connects the viewer to a page about to be made.
func (w *Window) viewDocuments(o *onerender.Options) {
	// A new page reads its documents afresh.
	w.viewed = viewedDocuments{}
	rule := w.app.cfg.DocumentRule
	if w.spec.Viewer == nil {
		// Without a viewer a frame shows HTML: what the rule or the source
		// supplies, else a file the usual rule or the app lets through.
		base, src := o.BaseURL, w.spec.DocumentSource
		o.Documents = func(address string) (out string, ok bool) {
			w.app.guard(FaultEventHandler, func() {
				answer := w.documentAnswer(rule, address)
				if answer.kind == documentSupplied {
					out, ok = string(answer.data), true
					return
				}
				if answer.kind == documentDefault && src != nil {
					if data, found := src(address); found && len(data) <= maxViewedData {
						out, ok = string(data), true
						return
					}
				}
				var path string
				var may bool
				switch answer.kind {
				case documentAllowed:
					path, may = pagePath(runtime.GOOS, address)
				case documentDefault:
					path, may = documentFile(address, base)
				}
				if may {
					// A PDF needs a viewer to be shown.
					if b, err := readBounded(path, maxLocalResource); err == nil && !bytes.HasPrefix(b, []byte("%PDF-")) {
						out, ok = string(b), true
					}
				}
			})
			return out, ok
		}
		return
	}
	o.Resources = withoutDocuments(o.Resources)
	base := o.BaseURL
	o.Documents = func(address string) (string, bool) {
		var out string
		var ok bool
		w.app.guard(FaultEventHandler, func() { out, ok = w.openViewed(address, base) })
		return out, ok
	}
	o.ImageSource = w.viewedImageInfo
}

func (w *Window) openViewed(address, base string) (string, bool) {
	for _, d := range w.viewed.docs {
		if d.address == address {
			return d.html, true
		}
	}
	if len(w.viewed.docs) >= maxViewedDocuments {
		return "", false
	}
	var data []byte
	found := false
	answer := w.documentAnswer(w.app.cfg.DocumentRule, address)
	switch answer.kind {
	case documentRefused:
		return "", false
	case documentSupplied:
		data, found = answer.data, true
	case documentDefault:
		if src := w.spec.DocumentSource; src != nil {
			data, found = src(address)
		}
	}
	if !found {
		path, ok := documentFile(address, base)
		if answer.kind == documentAllowed {
			path, ok = pagePath(runtime.GOOS, address)
		}
		if !ok {
			return "", false
		}
		b, err := readBounded(path, maxLocalResource)
		if err != nil {
			return "", false
		}
		data = b
	}
	if len(data) > maxViewedData-w.viewed.data {
		return "", false
	}
	doc, err := w.spec.Viewer.OpenDocument(data)
	if err != nil {
		w.errs = append(w.errs, fmt.Errorf("oneapp: document %s: %w", address, err))
		return "", false
	}
	d := &viewedDocument{address: address, doc: doc}
	// The grey browsers put round the pages of a PDF.
	ground := "#525659"
	if g, ok := doc.(interface{ Ground() color.Color }); ok {
		if c := g.Ground(); c != nil {
			rgb := color.NRGBAModel.Convert(c).(color.NRGBA)
			ground = fmt.Sprintf("#%02x%02x%02x", rgb.R, rgb.G, rgb.B)
		}
	}
	n := len(w.viewed.docs)
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>` + html.EscapeString(filepath.Base(address)) + `</title></head><body style="margin:0;padding-bottom:10px;background:` + ground + `">`)
	ratio := doc.PixelRatio()
	if !(ratio >= 0.01 && ratio <= 100) {
		ratio = 1
	}
	for i := range min(doc.PageCount(), maxViewedPages) {
		size, err := doc.PageSize(i)
		if err != nil || size.X < 1 || size.Y < 1 || size.X > 1<<15 || size.Y > 1<<15 {
			size = image.Point{}
		}
		d.sizes = append(d.sizes, size)
		if size.X == 0 {
			continue
		}
		// The ids make the fragment #page=N scroll to the page (PDF open
		// parameters, RFC 8118 section 3).
		fmt.Fprintf(&b, `<div id="page=%d" style="padding:10px 10px 0"><img alt="Page %d" src="%s%d/%d" width="%d" height="%d" style="display:block;margin:0 auto;max-width:100%%;height:auto"></div>`,
			i+1, i+1, viewedScheme, n, i, int(math.Round(float64(size.X)/ratio)), int(math.Round(float64(size.Y)/ratio)))
	}
	b.WriteString("</body></html>")
	d.html = b.String()
	w.viewed.docs = append(w.viewed.docs, d)
	w.viewed.data += len(data)
	return d.html, true
}

// documentFile resolves an address to a file a page may show: one in the folder
// of its base address or below, or a resource of the app.
func documentFile(address, base string) (string, bool) {
	path, ok := pagePath(runtime.GOOS, address)
	if !ok {
		return "", false
	}
	if u, err := url.Parse(address); err != nil || u.Scheme == "" {
		return path, true // localPath keeps these inside the resource folder
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	var roots []string
	if b, err := url.Parse(base); err == nil && b.Scheme == "file" {
		if dir, ok := localPath(b.ResolveReference(&url.URL{Path: "."}).String()); ok {
			roots = append(roots, dir)
		}
	}
	if dir, err := ResourceDir(); err == nil {
		roots = append(roots, dir)
	}
	for _, root := range roots {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			if rel, err := filepath.Rel(r, real); err == nil && filepath.IsLocal(rel) {
				return real, true
			}
		}
	}
	return "", false
}

func (w *Window) viewedImageInfo(address string) (onerender.ImageInfo, bool) {
	rest, ok := strings.CutPrefix(address, viewedScheme)
	if !ok {
		return onerender.ImageInfo{}, false
	}
	a, b, _ := strings.Cut(rest, "/")
	n, err1 := strconv.Atoi(a)
	i, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || n < 0 || n >= len(w.viewed.docs) || i < 0 || i >= len(w.viewed.docs[n].sizes) {
		return onerender.ImageInfo{}, false
	}
	size := w.viewed.docs[n].sizes[i]
	return onerender.ImageInfo{Width: float64(size.X), Height: float64(size.Y), Handle: viewedImage | uint64(n)<<32 | uint64(i)}, true
}

// viewedPixels renders a page the painter is about to draw, keeping the most
// recent ones.
func (w *Window) viewedPixels(handle uint64) (int, int, []byte, bool) {
	v := &w.viewed
	if v.pages == nil {
		v.pages, v.at = list.New(), map[uint64]*list.Element{}
	}
	e, ok := v.at[handle]
	if ok {
		v.pages.MoveToFront(e)
	} else {
		n, i := int(handle>>32&0x7fffffff), int(uint32(handle))
		if n >= len(v.docs) || i >= len(v.docs[n].sizes) {
			return 0, 0, nil, false
		}
		p := &viewedPage{handle: handle}
		w.app.guard(FaultEventHandler, func() {
			img, err := v.docs[n].doc.RenderPage(i)
			if err != nil {
				w.errs = append(w.errs, fmt.Errorf("oneapp: document %s page %d: %w", v.docs[n].address, i+1, err))
				return
			}
			if img != nil && !img.Rect.Empty() && img.Rect.Min == (image.Point{}) && img.Stride == 4*img.Rect.Dx() {
				p.img = img
			}
		})
		e = v.pages.PushFront(p)
		v.at[handle] = e
		if p.img != nil {
			v.bytes += len(p.img.Pix)
		}
		for v.bytes > maxViewedCache && v.pages.Len() > 1 {
			old := v.pages.Remove(v.pages.Back()).(*viewedPage)
			delete(v.at, old.handle)
			if old.img != nil {
				v.bytes -= len(old.img.Pix)
			}
		}
	}
	if p := e.Value.(*viewedPage); p.img != nil {
		return p.img.Rect.Dx(), p.img.Rect.Dy(), p.img.Pix, true
	}
	return 0, 0, nil, false
}
