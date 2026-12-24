package oneapp

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneui/changeset"
)

// A frame after one change in a page of a thousand rows: with no
// accessibility service, with one nobody asks, and with a screen reader.
func BenchmarkFrameAfterOneChange(b *testing.B) {
	var html strings.Builder
	html.WriteString(`<body><p id="st">0</p><input type="checkbox" id="box" aria-label="all"><ul id="list">`)
	for i := range 1000 {
		fmt.Fprintf(&html, `<li>row <b>%d</b> of <a href="#">many</a></li>`, i)
	}
	changes := []struct {
		name string
		do   func(b *testing.B, w *Window, n int)
	}{
		{"row", func(b *testing.B, w *Window, n int) {
			id, _ := w.doc.Find("#list li:nth-child(500) b")
			if err := w.doc.SetTextContent(id, strconv.Itoa(1000+n%2)); err != nil {
				b.Fatal(err)
			}
		}},
		{"click", func(b *testing.B, w *Window, n int) {
			id, _ := w.doc.Find("#box")
			w.performAction(a11y.NodeID(id), a11y.ActionPress, a11y.ActionArgs{})
		}},
		{"scroll", func(b *testing.B, w *Window, n int) {
			p := w.doc.Page()
			p.ScrollTo(p.Tree().Root(), 0, float64(100+n%2*100))
			w.doc.MarkDirty()
		}},
		// A row comes in at the front and goes again, so the page stays as long.
		{"insert", func(b *testing.B, w *Window, n int) {
			list, _ := w.doc.Find("#list")
			first, _ := w.doc.Find("#list li")
			if n%2 == 0 {
				if err := w.doc.Edit(changeset.NewRemove(first)); err != nil {
					b.Fatal(err)
				}
				return
			}
			row, text := w.doc.NewID(), w.doc.NewID()
			if err := w.doc.Edit(changeset.NewCreateElement(row, "li"), changeset.NewCreateText(text, "new row"),
				changeset.NewInsert(row, text, 0), changeset.NewInsert(list, row, first)); err != nil {
				b.Fatal(err)
			}
		}},
	}
	for _, c := range changes {
		for _, mode := range []string{"none", "connected"} {
			b.Run(c.name+"/"+mode, func(b *testing.B) {
				app, err := New(WithHeadless(true), WithHTML(html.String()))
				if err != nil {
					b.Fatal(err)
				}
				defer app.Close()
				if err := app.Start(b.Context()); err != nil {
					b.Fatal(err)
				}
				app.settle()
				w := app.Main()
				if mode == "connected" {
					w.bridge, w.prov = &toldBridge{}, &provider{}
					w.a11yActivated(w.prov, true)
				}
				n := 0
				b.ReportAllocs()
				for b.Loop() {
					n++
					c.do(b, w, n)
					app.settle()
				}
			})
		}
	}
}
