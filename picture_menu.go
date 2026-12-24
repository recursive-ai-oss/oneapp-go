package oneapp

// The context menu of a picture: right-clicking an img offers Copy Image.

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif"  // pictures a page may show
	_ "image/jpeg" // pictures a page may show
	"image/png"
	"net/url"
	"strings"
)

// maxCopyPixels bounds the pictures Copy Image decodes.
const maxCopyPixels = 1 << 26

// pictureMenu opens the context menu of the picture at x, y, and reports
// whether there is one there.
func (w *Window) pictureMenu(x, y float64) bool {
	n := w.domNode(w.doc.Page().ElementFromPoint(x, y))
	if n == nil || n.Tag() != "img" || n.Attributes()["src"] == "" {
		return false
	}
	src := n.Attributes()["src"]
	w.showEditMenu("context", []editRow{{label: "Copy Image", run: func() { w.copyImage(src) }}}, x, y)
	if w.text.menu != nil {
		w.text.menu.picture = true
	}
	return true
}

// copyImage puts the picture at src on the clipboard as a PNG.
func (w *Window) copyImage(src string) {
	data, ok := w.pictureBytes(src)
	if !ok {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxCopyPixels/cfg.Height {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return
	}
	_ = w.app.plat.Clipboard().SetData(map[string][]byte{mimePNG: b.Bytes()})
}

// pictureBytes loads what an img's src names: a data: URL (RFC 2397) or a
// resource of the page.
func (w *Window) pictureBytes(src string) ([]byte, bool) {
	if rest, ok := strings.CutPrefix(src, "data:"); ok {
		meta, body, found := strings.Cut(rest, ",")
		if !found {
			return nil, false
		}
		if strings.HasSuffix(meta, ";base64") {
			b, err := base64.StdEncoding.DecodeString(body)
			return b, err == nil
		}
		s, err := url.PathUnescape(body)
		return []byte(s), err == nil
	}
	if base, err := url.Parse(w.spec.BaseURL); err == nil && w.spec.BaseURL != "" {
		if ref, err := url.Parse(src); err == nil {
			src = base.ResolveReference(ref).String()
		}
	}
	resources, _ := w.loadResources()
	return resources(src)
}
