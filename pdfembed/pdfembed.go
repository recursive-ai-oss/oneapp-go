// Package pdfembed shows PDF documents inside pages: in iframe, object and embed
// elements. It is a package of its own so that apps which show no PDFs do not
// carry the PDF engine.
//
//	viewer, err := pdfembed.New(pdfembed.Options{})
//	// handle err
//	oneapp.Run(
//		oneapp.WithHTML(`<embed src="report.pdf" type="application/pdf" width="600" height="400">`),
//		oneapp.WithBaseURL(base),
//		oneapp.WithDocumentViewer(viewer),
//	)
package pdfembed

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"recursiveai.org/go/oneapp"
	"recursiveai.org/go/oneimage/pdf"
)

// Options configures the viewer. A zero field takes its default; a value out of
// range is refused by [New].
type Options struct {
	// DPI is the resolution pages are rendered at, 144 by default and at most
	// 600. It does not change the size they show at.
	DPI float64
	// MaxPages is the most pages of a document shown, 100 by default; later
	// pages are left out.
	MaxPages int
	// MaxBytes is the largest document read, 64 MiB by default.
	MaxBytes int
	// Password opens an encrypted document.
	Password string
	// Background is the paper colour, white by default.
	Background color.Color
	// Ground fills what is round the pages; nil is the grey of a browser.
	Ground color.Color
}

// maxPagePixels bounds one rendered page.
const maxPagePixels = 1 << 24

// ErrTooLarge reports a document over Options.MaxBytes.
var ErrTooLarge = errors.New("pdfembed: the document is too large")

type viewer struct{ o Options }

// New returns a viewer for PDF documents, for oneapp.WithDocumentViewer. A file
// that is damaged, encrypted without the password or not a PDF is not shown.
// A DPI that is negative, not a number or over 600, and a negative MaxPages or
// MaxBytes, are errors matching oneapp.ErrOutOfRange.
func New(o Options) (oneapp.DocumentViewer, error) {
	switch {
	case !(o.DPI >= 0 && o.DPI <= 600):
		return nil, fmt.Errorf("pdfembed: %w: a DPI of %g", oneapp.ErrOutOfRange, o.DPI)
	case o.MaxPages < 0:
		return nil, fmt.Errorf("pdfembed: %w: MaxPages %d", oneapp.ErrOutOfRange, o.MaxPages)
	case o.MaxBytes < 0:
		return nil, fmt.Errorf("pdfembed: %w: MaxBytes %d", oneapp.ErrOutOfRange, o.MaxBytes)
	}
	if o.DPI == 0 {
		o.DPI = 144
	}
	if o.MaxPages == 0 {
		o.MaxPages = 100
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 64 << 20
	}
	return viewer{o}, nil
}

// OpenDocument implements oneapp.DocumentViewer.
func (v viewer) OpenDocument(data []byte) (oneapp.ViewedDocument, error) {
	if len(data) > v.o.MaxBytes {
		return nil, ErrTooLarge
	}
	if !pdf.IsPDF(data[:min(len(data), 1024)]) {
		return nil, fmt.Errorf("pdfembed: not a PDF")
	}
	limits := pdf.DefaultLimits()
	limits.MaxImagePixels = maxPagePixels
	opts := []pdf.Option{pdf.WithDPI(v.o.DPI), pdf.WithRenderLimits(limits)}
	if v.o.Password != "" {
		opts = append(opts, pdf.WithPassword(v.o.Password))
	}
	if v.o.Background != nil {
		opts = append(opts, pdf.WithBackground(v.o.Background))
	}
	doc, err := pdf.Open(data, opts...)
	if err != nil {
		return nil, fmt.Errorf("pdfembed: %w", err)
	}
	return &document{doc: doc, pages: min(doc.NumPages(), v.o.MaxPages), dpi: v.o.DPI, ground: v.o.Ground}, nil
}

type document struct {
	doc    *pdf.Document
	pages  int
	dpi    float64
	ground color.Color
}

// Ground is the colour round the pages, nil for the default.
func (d *document) Ground() color.Color { return d.ground }

func (d *document) PageCount() int { return d.pages }

func (d *document) PageSize(i int) (image.Point, error) {
	w, h, err := d.doc.PageSize(i)
	if err != nil {
		return image.Point{}, fmt.Errorf("pdfembed: %w", err)
	}
	return image.Pt(w, h), nil
}

// A CSS pixel is 1/96 inch.
func (d *document) PixelRatio() float64 { return d.dpi / 96 }

func (d *document) RenderPage(i int) (*image.NRGBA, error) {
	p, err := d.doc.RenderPage(i)
	if err != nil {
		return nil, fmt.Errorf("pdfembed: %w", err)
	}
	out := image.NewNRGBA(image.Rect(0, 0, p.Rect.Dx(), p.Rect.Dy()))
	draw.Draw(out, out.Rect, p, p.Rect.Min, draw.Src)
	return out, nil
}
