package oneapp

import "runtime"

// DocumentRequest is a frame (iframe, object or embed) asking for a document.
type DocumentRequest struct {
	// Window shows the frame.
	Window *Window
	// Address is the frame's address, resolved against the page's base, and
	// File the local file it names, empty when it names none.
	Address, File string
}

type documentKind uint8

const (
	documentDefault documentKind = iota
	documentRefused
	documentAllowed
	documentSupplied
)

// DocumentAnswer says what a frame shows. The zero value is the usual rule:
// files in the page's folder, or among the app's own, are read and others are
// not.
type DocumentAnswer struct {
	kind documentKind
	data []byte
}

// RefuseDocument shows nothing in the frame.
func RefuseDocument() DocumentAnswer { return DocumentAnswer{kind: documentRefused} }

// AllowDocument reads the file wherever it is.
func AllowDocument() DocumentAnswer { return DocumentAnswer{kind: documentAllowed} }

// SupplyDocument shows data in place of what the address names.
func SupplyDocument(data []byte) DocumentAnswer {
	return DocumentAnswer{kind: documentSupplied, data: data}
}

// WithDocumentRule decides which documents the app's frames show. fn runs on
// the UI goroutine.
func WithDocumentRule(fn func(DocumentRequest) DocumentAnswer) Option {
	return appOption(func(c *config) { c.DocumentRule = fn })
}

func (w *Window) documentAnswer(rule func(DocumentRequest) DocumentAnswer, address string) DocumentAnswer {
	if rule == nil {
		return DocumentAnswer{}
	}
	file, _ := pagePath(runtime.GOOS, address)
	a := rule(DocumentRequest{Window: w, Address: address, File: file})
	if len(a.data) > maxViewedData {
		return RefuseDocument()
	}
	return a
}
