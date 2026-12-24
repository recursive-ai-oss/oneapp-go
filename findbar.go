package oneapp

import (
	"fmt"
	"image"
	"math"
	"strconv"

	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/onerender/raster"
	"recursiveai.org/go/oneui/changeset"
)

// The find bar: a small page of its own drawn over the window's page, so it is
// not in the app's document or layout. The page does the searching
// (highlights, scrolling); the bar holds the query and the count.

const (
	findWidth  = 344
	findHeight = 44
	findMargin = 8
	// findImageBase keeps the bar's picture apart from the page's image handles.
	findImageBase = onerender.ImageHandle(0x7f000000)
)

type findBar struct {
	doc     *native.Document
	input   onerender.NodeID
	count   changeset.NodeID
	query   string
	label   string
	focused bool
	img     *image.NRGBA
	version onerender.ImageHandle
	stale   bool
}

func findHTML(dark bool) string {
	bg, fg, line := "#ffffff", "#09090b", "#e4e4e7"
	if dark {
		bg, fg, line = "#18181b", "#fafafa", "#3f3f46"
	}
	return fmt.Sprintf(`<!DOCTYPE html><html><head><style>
html,body{margin:0;background:transparent;font:14px "Liberation Sans",sans-serif}
#bar{box-sizing:border-box;width:%[4]dpx;height:%[5]dpx;display:flex;align-items:center;gap:4px;padding:0 6px;border:1px solid %[3]s;border-radius:8px;background:%[1]s;color:%[2]s}
#q{flex:1;min-width:0;height:28px;box-sizing:border-box;border:1px solid %[3]s;border-radius:6px;padding:0 8px;background:%[1]s;color:%[2]s;font:inherit}
#n{min-width:64px;text-align:center;font-size:12px}
button{width:28px;height:28px;padding:0;border:0;border-radius:6px;background:transparent;color:%[2]s;font:inherit}
</style></head><body><div id="bar" role="search" aria-label="Find in page"><input id="q" type="text" aria-label="Find in page" spellcheck="false"><span id="n" role="status"></span><button id="prev" aria-label="Previous match">&#8593;</button><button id="next" aria-label="Next match">&#8595;</button><button id="close" aria-label="Close find bar">&#10005;</button></div></body></html>`,
		bg, fg, line, findWidth, findHeight)
}

// findFocused reports whether the find bar has the keyboard.
func (w *Window) findFocused() bool { return w.text.find != nil && w.text.find.focused }

// openFind opens the find bar, or gives it the keyboard again.
func (w *Window) openFind() {
	if f := w.text.find; f != nil {
		f.focused = true
		if st, ok := f.doc.Page().State(f.input); ok {
			f.doc.Page().SetSelectionRange(f.input, 0, utf16Len(st.Value), false)
		}
		w.findChanged(f)
		return
	}
	doc, err := native.New(native.Options{HTML: findHTML(w.DarkScheme()), Page: onerender.Options{
		Width: findWidth, Height: findHeight, DevicePixelRatio: w.doc.Page().DevicePixelRatio()}})
	if err != nil {
		w.errs = append(w.errs, fmt.Errorf("oneapp: find bar: %w", err))
		return
	}
	f := &findBar{doc: doc, focused: true}
	doc.Page().SetClipboard(clip{a: w.app.plat})
	in, _ := doc.Find("#q")
	n, _ := doc.Find("#n")
	f.input, f.count = doc.PageID(in), n
	doc.Page().Focus(f.input, onerender.FocusOptions{})
	w.text.find = f
	w.findChanged(f)
}

func (w *Window) closeFind() {
	if w.text.find == nil {
		return
	}
	w.text.find = nil
	w.doc.Page().ClearFind()
	w.repaint()
}

// findSync searches again when the bar's text changed.
func (w *Window) findSync(f *findBar) {
	st, _ := f.doc.Page().State(f.input)
	if st.Value != f.query {
		f.query = st.Value
		w.doc.Page().FindText(f.query, onerender.FindOptions{})
	}
	w.findChanged(f)
}

// findSet puts text in the bar and searches for it.
func (w *Window) findSet(f *findBar, query string) {
	f.doc.Page().SetValue(f.input, query)
	f.query = query
	w.doc.Page().FindText(query, onerender.FindOptions{})
	w.findChanged(f)
}

func (w *Window) findStep(f *findBar, forward bool) {
	if forward {
		w.doc.Page().FindNext()
	} else {
		w.doc.Page().FindPrevious()
	}
	w.findChanged(f)
}

// findStatus is the number of matches and the index of the active one.
func (w *Window) findStatus() (count, active int) {
	if w.text.find == nil || w.text.find.query == "" {
		return 0, -1
	}
	p := w.doc.Page()
	return p.FindCount(), p.FindActive()
}

func (w *Window) findChanged(f *findBar) {
	label := ""
	if count, active := w.findStatus(); f.query != "" {
		if count == 0 {
			label = "No results"
		} else {
			label = strconv.Itoa(active+1) + " of " + strconv.Itoa(count)
		}
	}
	if label != f.label {
		f.label = label
		if err := f.doc.SetTextContent(f.count, label); err != nil {
			w.errs = append(w.errs, err)
		}
	}
	w.findDirty()
}

func (w *Window) findDirty() {
	if f := w.text.find; f != nil {
		f.stale = true
		w.repaint()
	}
}

// origin is where the bar sits: the window's top right corner.
func (f *findBar) origin(w *Window) (x, y float64) {
	vw, _ := w.doc.Page().Viewport()
	return math.Max(vw-findWidth-findMargin, 0), findMargin
}

func (f *findBar) contains(w *Window, x, y float64) bool {
	ox, oy := f.origin(w)
	return x >= ox && x < ox+findWidth && y >= oy && y < oy+findHeight
}

func (w *Window) findPointer(f *findBar, e event.PointerButton) {
	ox, oy := f.origin(w)
	x, y := float64(e.X)-ox, float64(e.Y)-oy
	act := onerender.PointerUp
	if e.Down {
		act = onerender.PointerDown
		f.focused = true
	}
	f.doc.Pointer(act, x, y, native.ButtonOf(e.Button), native.ModifiersOf(e.Modifiers), e.Pointer != event.PointerMouse)
	if e.Down || e.Button != event.ButtonLeft {
		w.findDirty()
		return
	}
	for n := f.doc.NodeOf(f.doc.Page().ElementFromPoint(x, y)); n != 0; {
		node := f.doc.Ref().Node(n)
		if node == nil {
			break
		}
		switch node.Attributes()["id"] {
		case "prev":
			w.findStep(f, false)
			return
		case "next":
			w.findStep(f, true)
			return
		case "close":
			w.closeFind()
			return
		}
		p := node.Parent()
		if p == nil {
			break
		}
		n = p.ID()
	}
	w.findDirty()
}

// findKey handles a key while the bar has the keyboard.
func (w *Window) findKey(f *findBar, e event.Key) bool {
	k, c := native.KeyValue(e.Key, e.Modifiers)
	m := native.ModifiersOf(e.Modifiers)
	command := m&(onerender.ModControl|onerender.ModMeta) != 0 && m&onerender.ModAlt == 0
	switch {
	case k == "Escape":
		if e.Down {
			w.closeFind()
		}
	case k == "Enter" || k == "F3" || command && (k == "g" || k == "G"):
		if e.Down {
			w.findStep(f, m&onerender.ModShift == 0)
		}
	case command && (k == "f" || k == "F") && w.FindShortcut():
		if e.Down {
			w.openFind()
		}
	case len([]rune(k)) == 1 && !command && m&onerender.ModAlt == 0:
		// The character arrives as text.
	default:
		f.doc.Key(onerender.KeyInput{Key: k, Code: c, Modifiers: m, Repeat: e.Repeat}, e.Down)
		w.findSync(f)
	}
	return true
}

func (w *Window) paintFindBar(l *onerender.DisplayList) {
	f := w.text.find
	p := w.doc.Page()
	dpr := p.DevicePixelRatio()
	if f.stale || f.img == nil {
		f.doc.Resize(findWidth, findHeight, dpr)
		fr, err := f.doc.Paint()
		if err != nil {
			w.errs = append(w.errs, err)
			return
		}
		ro := raster.Options{DevicePixelRatio: dpr, Images: f.doc.Page()}
		pw, ph := ro.Size(findWidth, findHeight)
		img, err := raster.Render(fr.List, pw, ph, ro)
		if err != nil {
			w.errs = append(w.errs, err)
			return
		}
		f.img, f.stale = img, false
		f.version++
	}
	x, y := f.origin(w)
	_ = l.DrawImage(handleItem+16, onerender.ImageData{Image: findImageBase + f.version},
		onerender.Rect{X: x, Y: y, W: findWidth, H: findHeight})
}
