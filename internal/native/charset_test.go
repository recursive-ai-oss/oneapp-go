package native_test

import (
	"testing"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/onerender"
)

// A page given as a Go string is UTF-8 whether or not it says so.
func TestPageStringIsUTF8(t *testing.T) {
	const text = "café ✓ שלום 漢字"
	d, err := native.New(native.Options{HTML: `<body><p id="p">` + text + `</p>`, Page: onerender.Options{Width: 400, Height: 300}})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := d.Find("#p")
	if got := d.Ref().Node(id).TextContent(); got != text {
		t.Errorf("reference text %q", got)
	}
	if got := d.HTMLDocument().ElementByID("p").TextContent(); got != text {
		t.Errorf("page text %q", got)
	}
}
