package oneapp

// The clipboard with its formats and files, as a page and the harness see it.

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/onerender"
)

const (
	mimeText    = oneplatform.MIMEText
	mimeHTML    = "text/html"
	mimeURIList = "text/uri-list"
	mimePNG     = "image/png"

	// maxTransferFiles bounds the files of one paste or drop.
	maxTransferFiles = 256
)

var _ onerender.DataClipboard = clip{}

// ReadData is the clipboard as a paste event sees it: its text, its HTML, the
// local files of a text/uri-list (RFC 2483) and a picture as a PNG file
// (Clipboard API and events, "paste").
func (c clip) ReadData() *onerender.DataTransfer {
	cb := c.a.Clipboard()
	d := onerender.NewDataTransfer()
	if s := c.ReadText(); s != "" {
		d.SetData("text/plain", s)
	}
	if b := c.data(mimeHTML); len(b) > 0 {
		d.SetData(mimeHTML, string(b))
	}
	var paths []string
	for _, p := range uriListFiles(c.data(mimeURIList)) {
		if f, err := readFile(p); err == nil {
			d.AddFile(f)
			paths = append(paths, p)
		}
	}
	if c.doc != nil {
		c.doc.SetDroppedPaths(paths)
	}
	if offered, _ := cb.Offered(); len(d.Files()) == 0 {
		for _, m := range offered {
			if m == mimePNG {
				if b := c.data(mimePNG); len(b) > 0 {
					d.AddFile(onerender.File{Name: "image.png", Type: mimePNG, Size: int64(len(b)), LastModified: time.Now(), Data: b})
				}
				break
			}
		}
	}
	return d
}

// WriteData puts what a copy or cut listener set on the clipboard.
func (c clip) WriteData(d *onerender.DataTransfer) {
	items := map[string][]byte{}
	for _, t := range d.Types() {
		switch s := d.Data(t); {
		case s == "":
		case t == "text/plain":
			items[mimeText] = []byte(s)
		default:
			items[t] = []byte(s)
		}
	}
	if len(items) == 0 {
		return
	}
	if c.a.Clipboard().SetData(items) != nil {
		// A clipboard that holds text only.
		if b, ok := items[mimeText]; ok {
			c.WriteText(string(b))
		}
	}
}

func (c clip) data(m string) []byte {
	b, err := c.a.Clipboard().Data(m)
	if err != nil {
		return nil
	}
	return b
}

// uriListFiles returns the local paths a text/uri-list names; lines that are
// comments or name no local file are skipped (RFC 2483 section 5).
func uriListFiles(list []byte) []string {
	var out []string
	for _, l := range strings.Split(string(list), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' || !strings.HasPrefix(l, "file:") {
			continue
		}
		if p, ok := localPath(l); ok && len(out) < maxTransferFiles {
			out = append(out, p)
		}
	}
	return out
}

func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

func readFile(p string) (onerender.File, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return onerender.File{}, err
	}
	b, err := readBounded(p, maxLocalResource)
	if err != nil {
		return onerender.File{}, err
	}
	t, _, _ := strings.Cut(mime.TypeByExtension(filepath.Ext(p)), ";")
	return onerender.File{Name: filepath.Base(p), Type: t, Size: int64(len(b)), LastModified: fi.ModTime(), Data: b}, nil
}

// transferVerbs are the clipboard verbs.
func transferVerbs() []*verb {
	return []*verb{
		{name: "clipboard", windowed: true, doc: "Reads the clipboard: {available, text, html, files, image}; with set, setHtml, setFiles or setImage it is filled first.",
			args: []argSpec{{"set", kString, "text"}, {"setHtml", kString, "HTML fragment"}, {"setFiles", kArr, "absolute file paths"}, {"setImage", kString, "path of a PNG file"}},
			run:  func(c *call) (any, error) { return c.app.clipboardVerb(c) }},
	}
}

func (a *App) clipboardVerb(c *call) (any, error) {
	cb := a.plat.Clipboard()
	items := map[string][]byte{}
	if c.has("set") {
		s, err := c.str("set", "")
		if err != nil {
			return nil, err
		}
		items[mimeText] = []byte(s)
	}
	if c.has("setHtml") {
		s, err := c.str("setHtml", "")
		if err != nil {
			return nil, err
		}
		items[mimeHTML] = []byte(s)
	}
	if c.has("setFiles") {
		paths, err := c.strs("setFiles")
		if err != nil {
			return nil, err
		}
		var list strings.Builder
		for _, p := range paths {
			if !filepath.IsAbs(p) {
				return nil, vErr(codeInvalid, "setFiles needs absolute paths")
			}
			list.WriteString(fileURL(p) + "\r\n")
		}
		items[mimeURIList] = []byte(list.String())
	}
	if c.has("setImage") {
		p, err := c.str("setImage", "")
		if err != nil {
			return nil, err
		}
		b, err := readBounded(p, maxLocalResource)
		if err != nil {
			return nil, vErr(codeInvalid, "setImage: %v", err)
		}
		if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
			return nil, vErr(codeInvalid, "setImage needs a PNG file")
		}
		items[mimePNG] = b
	}
	if len(items) > 0 && cb.SetData(items) != nil {
		text, ok := items[mimeText]
		if !ok || len(items) > 1 || cb.SetText(string(text)) != nil {
			return nil, vErr(codeUnavailable, "the clipboard cannot hold these formats here")
		}
	}
	text, err := cb.Text()
	if err != nil && !errors.Is(err, oneplatform.ErrUnsupported) {
		return nil, vErr(codeInternal, "%v", err)
	}
	cl := clip{a: a.plat}
	files := uriListFiles(cl.data(mimeURIList))
	if files == nil {
		files = []string{}
	}
	res := map[string]any{"available": cb.Available(), "text": text, "html": nil, "files": files, "image": nil}
	if b := cl.data(mimeHTML); len(b) > 0 {
		res["html"] = string(b)
	}
	if b := cl.data(mimePNG); len(b) > 0 {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil {
			res["image"] = map[string]any{"width": cfg.Width, "height": cfg.Height, "bytes": len(b)}
		}
	}
	return res, nil
}
