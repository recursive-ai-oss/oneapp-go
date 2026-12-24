package pdfembed_test

import (
	"fmt"
	"testing"

	"recursiveai.org/go/oneapp/pdfembed"
)

// onePage is a page of 3 by 4 inches with a red rectangle; the reader rebuilds
// the cross-reference table it leaves out.
const onePage = "%PDF-1.4\n" +
	"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
	"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
	"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 216 288] /Contents 4 0 R >>\nendobj\n" +
	"4 0 obj\n<< /Length 27 >>\nstream\n1 0 0 rg 0 100 216 90 re f\nendstream\nendobj\n" +
	"trailer\n<< /Root 1 0 R >>\n%%EOF\n"

func ExampleNew() {
	// In an app: oneapp.WithDocumentViewer(viewer).
	viewer, err := pdfembed.New(pdfembed.Options{MaxPages: 10})
	if err != nil {
		fmt.Println(err)
		return
	}
	doc, err := viewer.OpenDocument([]byte(onePage))
	if err != nil {
		panic(err)
	}
	size, err := doc.PageSize(0)
	if err != nil {
		panic(err)
	}
	fmt.Println(doc.PageCount(), size, doc.PixelRatio())
	// Output: 1 (432,576) 1.5
}

func BenchmarkRenderPage(b *testing.B) {
	v, err := pdfembed.New(pdfembed.Options{})
	if err != nil {
		b.Fatal(err)
	}
	doc, err := v.OpenDocument([]byte(onePage))
	if err != nil {
		b.Fatal(err)
	}
	if img, err := doc.RenderPage(0); err != nil || img.NRGBAAt(100, 300).G != 0 {
		b.Fatal("the rectangle is missing", err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := doc.RenderPage(0); err != nil {
			b.Fatal(err)
		}
	}
}
