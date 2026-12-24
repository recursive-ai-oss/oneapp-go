package oneapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"recursiveai.org/go/oneapp/internal/hostclip"
	"recursiveai.org/go/oneapp/internal/listen"
	"recursiveai.org/go/oneapp/internal/native"
	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/oneapp/undo"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneplatform/event"
	"recursiveai.org/go/oneplatform/placement"
	"recursiveai.org/go/onerender"
	_ "recursiveai.org/go/onerender/defaultfonts" // text needs fonts; the default set is Liberation, Carlito and Caladea
	"recursiveai.org/go/oneui"
)

// Window is one window of an App: its platform window, its page, the
// components mounted in it and the presenter that draws it. A Window belongs
// to the UI goroutine.
type Window struct {
	pickingColor bool          // the system\'s colour dialog is open
	history      *undo.History // the app's own edits, nil until used
	onLink       listen.List[func(*LinkActivation)]
	onPrint      listen.List[func(PrintResult, error)]

	text    textState
	fontSet *onerender.Fonts
	viewed  viewedDocuments
	disp    windowDisplay
	pending []pendingDefault // events whose default is the app's

	app  *App
	id   string
	plat *oneplatform.Window
	// styleHidCursor is set while the pointer is over "cursor: none".
	styleHidCursor bool
	doc            *native.Document
	mh             *mediaHost
	ctx            *oneui.Context
	pres           present.Presenter
	spec           config
	role           Role
	parent         *Window
	primary        bool // the app's main window

	closed        bool
	invalid       bool
	drawn         bool
	frames        int
	pageCreations int
	lastPtr       struct{ x, y float64 }
	textActive    bool
	bridge        a11y.Bridge
	prov          *provider
	a11yDirty     bool
	ax            *axTree                // the accessibility tree kept while a client listens
	live          map[a11y.NodeID]string // what each live region last said
	penPressure   float64                // of the pen contact in progress
	finger        event.Touch            // the last report of the first finger down
	pinchFrom     float64                // the zoom when the touchpad pinch in progress began
	unmagnified   float64                // the zoom a smart magnify returns to, 0 when not magnified
	printed       printState             // the last print
	drag          dragState
	wakeAt        float64 // host ms at which the page next needs its clock
	errs          []error
	beforeFns     listen.List[func()]
	onFiles       listen.List[func([]string)]
	title         string
	keepAbove     bool
	floating      bool               // a headless picture-in-picture window, "above" the others
	heldKey       onerender.KeyInput // a character key waiting for its Text event
	hasHeld       bool
	wantAbove     bool // keep-above requested at open, not yet applied
	root          oneui.Component
	windowExtra
	hidden    bool
	hiddenAt  int           // App.hides when the window was last hidden
	virtual   virtualWindow // where a headless window is
	seen      observed
	takenText bool // the preview took the key that types the next text
}

// touch hands the page one contact at x, y (the window's logical pixels).
func (w *Window) touch(phase event.TouchPhase, id int, x, y float64, pressure float32) {
	z := w.pageScale()
	act := onerender.TouchEnd
	switch phase {
	case event.TouchDown:
		act = onerender.TouchStart
	case event.TouchMove:
		act = onerender.TouchMove
	case event.TouchCancel:
		act = onerender.TouchCancel
	}
	w.doc.Touch(act, onerender.TouchPoint{ID: id, X: cssPx(x / z), Y: cssPx(y / z), Force: float64(pressure)})
}

type clip struct {
	a   *oneplatform.App
	doc *native.Document // told the paths of pasted files; may be nil
}

func (c clip) ReadText() string {
	s, _ := c.a.Clipboard().Text()
	return s
}

// A copy has no way to report a clipboard that refuses it.
func (c clip) WriteText(s string) { _ = c.a.Clipboard().SetText(s) }

func (a *App) openMain() (*Window, error) {
	s := a.cfg
	s.scheme, s.zoom = SchemeSystem, 0 // the app's own choices, held by the app
	s.zoomKeys, s.findKey, s.printKey, s.followText = nil, nil, nil, nil
	if s.role == "" {
		s.role = RoleToplevel
	}
	return a.open(s, true)
}

// NewWindow opens another window: a second toplevel, a dialog, an overlay or a
// popup, according to the options. Sizes default to 480 x 320. The app's
// choices for every window carry over; the options override them.
func (a *App) NewWindow(opts ...WindowOption) (*Window, error) {
	c := &a.cfg
	s := config{
		role: RoleToplevel, ID: c.ID, Scrollbars: c.Scrollbars, Headless: c.Headless,
		DocumentSource: c.DocumentSource, Viewer: c.Viewer, formTheme: c.formTheme, Hook: c.Hook,
		Setup: c.Setup, BeforeFrame: c.BeforeFrame, Presenter: c.Presenter, BaseURL: c.BaseURL,
		Stylesheets: c.Stylesheets, Fonts: c.Fonts, FontFiles: c.FontFiles, Icon: c.Icon, IconFile: c.IconFile,
		NoContextMenu: c.NoContextMenu, windows: c.windows,
	}
	for _, o := range opts {
		o.applyWindow(&s)
	}
	if s.Width == 0 || s.Height == 0 {
		s.Width, s.Height = 480, 320
	}
	return a.open(s, false)
}

func (a *App) open(s config, main bool) (*Window, error) {
	if s.Title == "" {
		s.Title = a.cfg.Title
	}
	var plat *oneplatform.Window
	var err error
	if s.role == RolePopup && s.parent != nil && s.popup != nil {
		plat, err = a.plat.NewPopup(s.parent.plat, oneplatform.Popup{
			Width: s.Width, Height: s.Height, Grab: s.popup.Grab, SoftwareSurface: true,
			AnchorRect: placement.Rect{X: int(s.popup.Anchor.X), Y: int(s.popup.Anchor.Y), Width: int(s.popup.Anchor.W), Height: int(s.popup.Anchor.H)},
		})
	} else {
		wo := []oneplatform.WindowOption{oneplatform.WithTitle(s.Title), oneplatform.WithAppID(s.ID), oneplatform.WithSize(s.Width, s.Height), oneplatform.WithSoftwareSurface(true)}
		if s.MinWidth > 0 || s.MinHeight > 0 {
			wo = append(wo, oneplatform.WithMinSize(s.MinWidth, s.MinHeight))
		}
		if s.MaxWidth > 0 || s.MaxHeight > 0 {
			wo = append(wo, oneplatform.WithMaxSize(s.MaxWidth, s.MaxHeight))
		}
		if s.NotResizable {
			wo = append(wo, oneplatform.WithResizable(false))
		}
		if s.transparent {
			wo = append(wo, oneplatform.WithTransparent(true))
		}
		switch s.Decorations {
		case DecorationsNone:
			wo = append(wo, oneplatform.WithDecorations(oneplatform.DecorationsNone))
		case DecorationsClient:
			wo = append(wo, oneplatform.WithDecorations(oneplatform.DecorationsClient))
		}
		if s.role == RoleDialog && s.parent != nil {
			wo = append(wo, oneplatform.WithDialogParent(s.parent.plat))
		}
		if s.role == RoleOverlay && s.overlay != nil {
			wo = append(wo, oneplatform.WithOverlay(overlayOf(s.overlay)))
		}
		var icons []image.Image
		if s.IconFile != "" || len(s.Icon) > 0 {
			icons, err = loadIcons(s.IconFile, s.Icon)
			if err != nil {
				return nil, err
			}
			wo = append(wo, oneplatform.WithIcons(icons...))
		}
		plat, err = a.plat.NewWindow(wo...)
		if err == nil && len(icons) > 0 {
			// For backends that take an icon only from a window that exists.
			// No theme name: a desktop that has one for the app would show it
			// in place of the icon the app chose.
			_ = plat.SetIcon(icons, "") // not every desktop has window icons
		}
		if err != nil && s.role == RoleOverlay {
			return nil, err
		}
	}
	if err != nil {
		return nil, fmt.Errorf("oneapp: open window: %w", err)
	}
	a.nextWin++
	w := &Window{app: a, plat: plat, spec: s, primary: main, role: s.role, parent: s.parent, title: s.Title, invalid: true}
	w.id = strconv.Itoa(a.nextWin)
	// Registered before the page mounts, so components find their window
	// (WindowOf) from OnMounted.
	a.windows = append(a.windows, w)
	if err := w.newPage(); err != nil {
		a.windows = a.windows[:len(a.windows)-1]
		plat.Close()
		return nil, err
	}
	a.byID[plat.ID()] = w
	if main {
		a.mainPlatform.Store(plat)
	}
	if s.KeepAbove {
		// The compositor only knows the window once it has content; applied after the first frame.
		w.wantAbove = true
	}
	w.openPlacement()
	w.attachA11y()
	w.drawWhileResizing()
	a.windowsChanged()
	return w, nil
}

func overlayOf(o *OverlayOptions) oneplatform.Overlay {
	return oneplatform.Overlay{Layer: oneplatform.LayerTop, Anchors: o.Anchors, MarginTop: o.Margin, MarginRight: o.Margin, MarginBottom: o.Margin, MarginLeft: o.Margin,
		ClickThrough: o.ClickThrough, Namespace: o.Namespace, FallbackToToplevel: o.FallbackToToplevel, ExclusiveZone: -1}
}

func (w *Window) isMain() bool { return (w.primary || w.role == RoleToplevel) && !w.spec.NotMain }

// newPage makes the document, mounts the root component and the presenter.
func (w *Window) newPage() error {
	if w.spec.scheme != SchemeSystem {
		w.disp.scheme = w.spec.scheme
	}
	if w.disp.zoom == 0 && w.spec.zoom > 0 {
		w.disp.zoom = clampZoom(w.spec.zoom)
	}
	if w.disp.zoom == 0 {
		w.disp.zoom = clampZoom(w.app.cfg.Zoom)
	}
	vw, vh, dpr := w.pageView()
	media := w.media()
	po := onerender.Options{Width: vw, Height: vh, DevicePixelRatio: dpr, Media: &media, Scripting: true, FormTheme: w.spec.formTheme,
		// An app's own window may keep its dialogs open however often it is
		// asked, unlike a web page.
		DialogCancelAlwaysCancelable: true}
	if w.spec.Scrollbars == ScrollbarsClassic {
		po.Scrollbars = onerender.ScrollbarsClassic
	}
	fonts, err := w.fonts()
	if err != nil {
		return err
	}
	po.Fonts = fonts
	po.BaseURL = w.spec.BaseURL
	po.Resources, po.Pending = w.loadResources()
	w.viewDocuments(&po)
	doc, err := native.New(native.Options{HTML: w.spec.HTML, Page: po, Hook: w.spec.Hook, Host: windowHost{w}, OnError: func(e error) { w.errs = append(w.errs, e) },
		Protect:    func(fn func()) { w.app.guard(FaultEventHandler, fn) },
		OnRejected: func(r *native.RejectedChange) { w.rejected((*ChangeRejected)(r)) }})
	if err != nil {
		return fmt.Errorf("oneapp: page: %w", err)
	}
	w.doc = doc
	if w.mh != nil {
		w.mh.closeAll() // the players of the page this one replaces
	}
	w.mh = newMediaHost(w)
	doc.SetFullscreenHost(w)
	doc.Page().SetMediaHost(w.mh)
	w.watchInput()
	w.watchDrags()
	w.pageCreations++
	w.initText()
	w.pending = nil
	w.watch()
	if v := w.app.ext.visited; len(v) > 0 {
		doc.Page().SetVisitedURLs(v)
	}
	doc.Page().SetClipboard(clip{w.app.plat, doc})
	w.watchFileInputs()
	w.watchForms()
	// Without wrapping, focus stays outside the page past either end: an
	// application window has no browser controls to take it.
	wrap := !w.spec.windows.noTabWrap
	doc.Page().SetInputOptions(onerender.InputOptions{WrapTabNavigation: wrap, ShiftTabLeavesPage: !wrap})
	// Kit text components reach the clipboard through this seam: they cannot
	// through the change-set protocol.
	cb := clip{a: w.app.plat}
	hostclip.Set(func(fn func(string)) { fn(cb.ReadText()) }, cb.WriteText)
	w.ctx = oneui.New(doc.Sink(), oneui.WithScheduler(w.app.sched), oneui.WithErrorHandler(func(e error) { w.errs = append(w.errs, e) }))
	if w.spec.Setup != nil {
		w.spec.Setup(doc)
	}
	if w.spec.Root != nil {
		w.root = w.spec.Root()
		if err := w.ctx.Mount(w.root); err != nil {
			return fmt.Errorf("oneapp: mount: %w", err)
		}
		// A first render the document cannot apply (a custom element's property with no
		// ElementInterop hook) stops the app naming the cause, not a blank window.
		if len(w.errs) > 0 {
			return fmt.Errorf("oneapp: mount: %w (set the ElementInterop hook with WithElementHook)", errors.Join(w.errs...))
		}
	}
	var tgt present.Target
	if w.app.cfg.Headless || w.plat.CanPresentPixels() {
		tgt = w.plat
	}
	if w.app.cfg.Headless {
		tgt = nil
	}
	bg := color.Color(color.White)
	reason := present.ReasonRequested
	if os.Getenv("ONEAPP_PRESENTER") == "cpu" {
		reason = present.ReasonEnvironment
	}
	gpu := w.app.cfg.Presenter == PresenterAuto && !w.app.cfg.Headless
	if w.spec.transparent {
		bg, gpu, reason = color.Transparent, false, present.ReasonTransparent
	}
	w.pres = present.New(present.Options{
		CPUOptions: present.CPUOptions{Background: bg, Images: w.images(), Target: tgt},
		GPU:        gpu,
		CPUReason:  reason,
	})
	return nil
}

// ID returns the window's id, which no other window of the app has.
func (w *Window) ID() string { return w.id }

// Role says what the window is for.
func (w *Window) Role() Role { return w.role }

// Parent returns the window this one is a dialog or popup of, or nil.
func (w *Window) Parent() *Window { return w.parent }

// Page returns the window's document layer.
func (w *Window) Page() Page { return w.doc }

// Context returns the component context of the window.
func (w *Window) Context() *oneui.Context { return w.ctx }

// Platform returns the platform window.
func (w *Window) Platform() *oneplatform.Window { return w.plat }

// Title returns the window's title.
func (w *Window) Title() string { return w.title }

// SetTitle changes the title.
func (w *Window) SetTitle(t string) { w.title = t; w.plat.SetTitle(t) }

// Closed reports whether the window is closed.
func (w *Window) Closed() bool { return w.closed }

// Presenter reports how the window is drawn: PresenterCPU, PresenterGPU or
// PresenterNone.
func (w *Window) Presenter() PresenterKind {
	if w.app.cfg.Headless {
		return PresenterNone
	}
	return presenterKind(w.pres.Kind())
}

// Invalidate brings the page up to date and schedules a frame; no frame is
// drawn when nothing changed.
func (w *Window) Invalidate() { w.invalid = true }

// Close closes the window at once. Unlike its close button, it does not ask
// the function given to [WithCloseRequested].
func (w *Window) Close() { w.destroy() }

// KeepAbove reports whether the window is kept above ordinary windows.
func (w *Window) KeepAbove() bool { return w.floating || w.plat.KeepAbove() }

// SetKeepAbove asks for the window to stay above ordinary windows.
func (w *Window) SetKeepAbove(on bool) error {
	err := w.plat.SetKeepAbove(on)
	w.keepAbove = on
	return err
}

// Size returns the content size in logical pixels.
func (w *Window) Size() (int, int) { return w.plat.Size() }

// Scale returns the window's physical pixels per logical pixel.
func (w *Window) Scale() float64 { return w.plat.Scale() }

// OnBeforeFrame registers fn to run once per frame the window draws, before it
// paints. An edit it makes is in that frame.
// The returned function removes it.
func (w *Window) OnBeforeFrame(fn func()) (remove func()) {
	return w.beforeFns.Add(fn)
}

func (w *Window) destroy() {
	if w.closed {
		return
	}
	w.closed = true
	if w.mh != nil {
		w.mh.closeAll()
	}
	w.closeMenuBar()
	if w.bridge != nil {
		w.bridge.Close()
	}
	for _, o := range w.app.windows {
		if o != w && !o.closed && o.parent == w && o.role != RoleToplevel {
			o.destroy()
		}
	}
	w.plat.Close()
	delete(w.app.byID, w.plat.ID())
	w.app.windowsChanged()
	if fn := w.spec.OnClosed; fn != nil {
		fn(w)
	}
	if w.pres != nil {
		w.pres.Close()
	}
}

// loadIcons decodes the window's icon, the file winning over the bytes, into
// the sizes a desktop picks from.
func loadIcons(file string, b []byte) ([]image.Image, error) {
	if file != "" {
		var err error
		if b, err = os.ReadFile(file); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrIcon, err)
		}
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrIcon, err)
	}
	src := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(src, src.Rect, img, img.Bounds().Min, draw.Src)
	// Desktops pick the size that fits their panel: offer the usual ones up to the picture's own.
	var icons []image.Image
	for _, n := range []int{16, 22, 24, 32, 48, 64, 128, 256} {
		if n <= src.Rect.Dx() && n <= src.Rect.Dy() {
			icons = append(icons, scaleBox(src, n, n))
		}
	}
	if len(icons) == 0 || icons[len(icons)-1].Bounds().Dx() != src.Rect.Dx() || src.Rect.Dx() != src.Rect.Dy() {
		icons = append(icons, src)
	}
	return icons, nil
}

// scaleBox shrinks img to w x h by averaging the source pixels under each target pixel.
func scaleBox(img *image.NRGBA, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, (y+1)*sh/h
		if y1 == y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, (x+1)*sw/w
			if x1 == x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, n int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					p := img.Pix[yy*img.Stride+xx*4:]
					al := int(p[3])
					r += int(p[0]) * al
					g += int(p[1]) * al
					b += int(p[2]) * al
					a += al
					n++
				}
			}
			o := out.Pix[y*out.Stride+x*4:]
			if a > 0 {
				o[0], o[1], o[2] = byte(r/a), byte(g/a), byte(b/a)
			}
			o[3] = byte(a / n)
		}
	}
	return out
}

func (w *Window) syncSize() {
	if !w.pendingSize() {
		return
	}
	if vw, vh, dpr := w.pageView(); vw > 0 && vh > 0 {
		// The page fires the window's resize event at the next frame.
		w.doc.Resize(vw, vh, dpr)
		w.a11yDirty = true
	}
}

func (w *Window) needsFrame() bool {
	return !w.hidden && (!w.drawn || w.invalid || w.doc.Dirty() || w.pendingSize())
}

func (w *Window) pendingSize() bool {
	vw, vh, dpr := w.pageView()
	hw, hh := w.doc.Page().Viewport()
	return vw != hw || vh != hh || dpr != w.doc.Page().DevicePixelRatio()
}

// tick advances the page clock when it has something to do (an animation, the
// caret) so an idle page costs nothing.
func (w *Window) tick(now float64) {
	// Compare with the wake the loop slept for: asked again, the page names the
	// next one, which is never due yet.
	if w.wakeAt <= now {
		w.doc.SetTime(now)
	}
}

// frame draws the page if anything changed.
// flushKey delivers a held character key that no Text event followed, a key
// that makes no text in the layout.
func (w *Window) flushKey() {
	if w.hasHeld {
		w.hasHeld = false
		w.pageKey(w.heldKey, true)
	}
}

func (w *Window) frame() {
	w.flushKey()
	if !w.closed {
		w.doc.EndComposition()
	}
	if w.closed || !w.needsFrame() {
		return
	}
	w.syncSize()
	w.invalid = false
	w.doc.TakeDirty()
	for f := range w.beforeFns.All() {
		f()
	}
	if w.spec.BeforeFrame != nil {
		w.spec.BeforeFrame(w)
	}
	if w.doc.Dirty() { // BeforeFrame edits are in this frame
		w.doc.TakeDirty()
	}
	fr, err := w.doc.Paint()
	if err != nil {
		w.errs = append(w.errs, err)
		return
	}
	first := !w.drawn
	w.drawn = true
	if first {
		w.doc.Dispatch(onerender.NodeWindow, &onerender.Event{Type: "pageshow"})
	}
	if fr.Empty && !first {
		// The tree can change where nothing is painted: text for screen readers
		// only, or an ARIA state.
		w.a11yDirty = true
		w.notifyA11y()
		return
	}
	if err := w.pres.Present(context.Background(), fr, w.doc.Page().DevicePixelRatio()); err != nil {
		w.errs = append(w.errs, err)
		return
	}
	w.frames++
	w.disp.changed, w.disp.trimmed = time.Now(), false
	if first && w.wantAbove {
		w.applyKeepAbove()
	}
	w.a11yDirty = true
	w.updateTextInput()
	w.notifyA11y()
}

func (w *Window) updateTextInput() {
	on := false
	var rect placement.Rect
	if id := w.doc.ActiveElement(); id != 0 {
		if n := w.doc.Ref().Node(id); n != nil && isTextControl(n.Tag(), n.Attributes()["type"]) {
			on = true
			page := w.doc.Page()
			r, ok := w.doc.CaretRect()
			if page.Composing() {
				// The candidate window belongs under the start of the
				// composition, not under its caret.
				r, ok = w.doc.CompositionRect()
			}
			if ok {
				z := w.pageScale()
				rect = placement.Rect{X: int(r.X * z), Y: int(r.Y * z), Width: int(math.Max(r.W*z, 1)), Height: int(math.Max(r.H*z, 1))}
			}
		}
	}
	if on != w.textActive || on {
		w.plat.SetTextInput(oneplatform.TextInput{Active: on, Area: rect})
		w.textActive = on
	}
}

func isTextControl(tag, typ string) bool {
	switch tag {
	case "textarea":
		return true
	case "input":
		switch strings.ToLower(typ) {
		case "", "text", "search", "email", "url", "tel", "password", "number":
			return true
		}
	}
	return false
}

// keyValue is the page's key and code of a key event. A press the input method
// took has the key "Process" (UI Events KeyboardEvent key values), so nothing
// types its character or acts on it: the text arrives as composition or text.
func keyValue(e event.Key) (key, code string) {
	key, code = native.KeyValue(e.Key, e.Modifiers)
	if e.Processed {
		key = "Process"
	}
	return key, code
}

// handle routes one platform event into the page.
func (w *Window) handle(ev event.Event) {
	now := w.app.nowMS()
	w.doc.Page().SetTime(now)
	if _, isText := ev.(event.Text); !isText {
		w.flushKey()
	}
	switch ev.(type) {
	case event.Composition, event.Text:
	default:
		w.doc.EndComposition()
	}
	switch e := ev.(type) {
	case event.Key:
		k, c := keyValue(e)
		in := onerender.KeyInput{Key: k, Code: c, Modifiers: native.ModifiersOf(e.Modifiers), Repeat: e.Repeat, Location: keyLocation(c)}
		if w.previewKey(in, e) {
			return
		}
	case event.Text:
		if w.takenText {
			w.takenText = false
			return
		}
	}
	w.traceInput(ev)
	if w.dragEvent(ev) || w.duringSystemDrag(ev) {
		return
	}
	if w.intercept(ev) {
		return
	}
	if w.textInput(ev) {
		return
	}
	defer w.textAfter(ev)
	switch e := ev.(type) {
	case event.Resize, event.ScaleChanged:
		w.invalid = true
	case event.ContextMenuClosed:
		w.systemMenuClosed(e.ID)
	case event.CloseRequested:
		if fn := w.spec.OnCloseRequested; fn != nil && !fn(w) {
			return
		}
		w.destroy()
	case event.PopupDismissed:
		w.closed = true
		delete(w.app.byID, w.plat.ID())
		w.app.windowsChanged()
		if fn := w.spec.OnClosed; fn != nil {
			fn(w)
		}
	case event.Touch:
		switch {
		case e.Pointer != event.PointerTouch:
		case e.Primary:
			// The page is told with the pointer events that follow, which the
			// window's own long press and selection handles may keep.
			w.finger = e
		default:
			w.touch(e.Phase, e.ID, float64(e.X), float64(e.Y), e.Pressure)
		}
		// The pointer events that emulate a pen follow its contact and carry
		// no pressure of their own.
		if e.Pointer == event.PointerPen && e.Primary {
			w.penPressure = float64(e.Pressure)
		}
	case event.PointerMove:
		z := w.pageScale()
		x, y := cssPx(float64(e.X)/z), cssPx(float64(e.Y)/z)
		w.lastPtr.x, w.lastPtr.y = x, y
		switch e.Pointer {
		case event.PointerPen:
			w.doc.Pen(onerender.PointerMove, x, y, 0, native.ModifiersOf(e.Modifiers), w.penPressure)
		case event.PointerTouch:
			w.touch(event.TouchMove, w.finger.ID, float64(e.X), float64(e.Y), w.finger.Pressure)
			w.dragPastEdge(x, y, true)
		default:
			w.doc.Pointer(onerender.PointerMove, x, y, 0, native.ModifiersOf(e.Modifiers), false)
			w.dragPastEdge(x, y, false)
		}
		w.updateCursor(x, y)
	case event.PointerButton:
		if w.sideButton(e) {
			return
		}
		act := onerender.PointerUp
		if e.Down {
			act = onerender.PointerDown
		}
		z := w.pageScale()
		x, y := cssPx(float64(e.X)/z), cssPx(float64(e.Y)/z)
		if e.Pointer == event.PointerPen {
			w.doc.Pen(act, x, y, native.ButtonOf(e.Button), native.ModifiersOf(e.Modifiers), w.penPressure)
			return
		}
		if e.Pointer == event.PointerTouch {
			phase := event.TouchUp
			switch {
			case e.Down:
				phase = event.TouchDown
			case w.finger.Phase == event.TouchCancel:
				phase = event.TouchCancel
			}
			w.touch(phase, w.finger.ID, float64(e.X), float64(e.Y), w.finger.Pressure)
			return
		}
		w.doc.Pointer(act, x, y, native.ButtonOf(e.Button), native.ModifiersOf(e.Modifiers), false)
	case event.PointerInside:
		if !e.Inside {
			w.doc.Pointer(onerender.PointerLeave, w.lastPtr.x, w.lastPtr.y, 0, 0, false)
		}
	case event.Scroll:
		w.wheelInput(e)
	case event.Key:
		k, c := keyValue(e)
		in := onerender.KeyInput{Key: k, Code: c, Modifiers: native.ModifiersOf(e.Modifiers), Repeat: e.Repeat, Location: keyLocation(c)}
		if e.Down && len([]rune(k)) == 1 && in.Modifiers&(onerender.ModControl|onerender.ModAlt|onerender.ModMeta) == 0 {
			// The page inserts the character of a one-character key itself, but the
			// text the layout made arrives next as a Text event; hold the key so it
			// carries that text and nothing is inserted twice.
			w.heldKey, w.hasHeld = in, true
			return
		}
		w.pageKey(in, e.Down)
		if e.Down {
			w.zoomKey(k, e.Modifiers)
			w.printKey(k, e.Modifiers)
		}
	case event.Text:
		if controlOnly(e.Text) {
			// A shortcut such as Ctrl+A can reach us as the control character the keyboard layout
			// makes for it (U+0001); the key event already acted, and the character is not text.
			return
		}
		if w.hasHeld {
			in := w.heldKey
			w.hasHeld = false
			if r := []rune(e.Text); len(r) == 1 {
				in.Key = e.Text
				w.pageKey(in, true)
				return
			}
			w.pageKey(in, true)
		}
		if w.dateFocused() {
			// The segments of a date field take keys, not inserted text.
			for _, r := range e.Text {
				in := onerender.KeyInput{Key: string(r)}
				w.doc.Key(in, true)
				w.doc.Key(in, false)
			}
			return
		}
		w.doc.Text(e.Text)
	case event.Composition:
		w.doc.Composition(e.Text, e.CursorStart)
		if e.CursorStart >= 0 && e.CursorEnd > e.CursorStart {
			w.doc.CompositionTarget(e.CursorStart, e.CursorEnd)
		}
	case event.Focus:
		w.invalid = true
	case event.Pinch:
		w.pinch(e)
	case event.SmartMagnify:
		w.smartMagnify()
	}
}

func (w *Window) updateCursor(x, y float64) {
	c, ok := w.doc.Page().CursorAt(x, y)
	if !ok {
		return
	}
	kind := c.Kind
	if (kind == "" || kind == "auto") && w.overSelectableText(x, y) {
		// CSS UI 4: auto is a text cursor over selectable text.
		kind = "text"
	}
	w.disp.cursor = kind
	w.plat.SetCursor(cursorFor(kind))
	// "cursor: none" hides the pointer over the element (CSS UI 4); only what
	// the style hid is shown again.
	if hide := kind == "none"; hide != w.styleHidCursor {
		w.styleHidCursor = hide
		w.plat.SetCursorHidden(hide)
	}
}

// click presses and releases the primary button at x, y (CSS px of the window)
// through the platform's input injector, so it takes the route real input takes.
func (w *Window) click(x, y float64) {
	j := w.injector()
	j.PointerMove(w.plat, float32(x), float32(y))
	j.PointerButton(w.plat, event.ButtonLeft, true)
	j.PointerButton(w.plat, event.ButtonLeft, false)
}

// Capture returns the window's picture in device pixels, read from src and not
// premultiplied. The image is the caller's.
func (w *Window) Capture(src CaptureSource) (*image.NRGBA, error) {
	switch src {
	case CaptureGPU:
		if w.pres == nil || present.StatusOf(w.pres).Kind != present.GPU {
			return nil, ErrGPUUnavailable
		}
		if img := w.pres.Image(); img != nil {
			return img, nil
		}
		return nil, errors.New("oneapp: the GPU frame could not be read back")
	case CaptureRaster:
		return w.rasterImage()
	case CaptureWindow:
		if img := w.lastDrawn(); img != nil {
			return img, nil
		}
		return nil, errors.New("oneapp: the window has not drawn a frame yet")
	}
	if img := w.lastDrawn(); img != nil {
		return img, nil
	}
	return w.rasterImage()
}

// lastDrawn is a copy of the window's back buffer, nil before the first frame.
func (w *Window) lastDrawn() *image.NRGBA {
	src := w.pres.Image()
	if src == nil {
		return nil
	}
	dst := image.NewNRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

// applyKeepAbove sets the option requested at open. A compositor that has not
// mapped the window yet reports no window, so it retries on a timer for a few
// seconds; each attempt runs on the loop.
func (w *Window) applyKeepAbove() {
	w.wantAbove = false
	if w.SetKeepAbove(true) == nil {
		return
	}
	go func() {
		for i := 0; i < 25; i++ {
			time.Sleep(200 * time.Millisecond)
			done := make(chan bool, 1)
			if !w.app.Post(func() { done <- w.closed || w.SetKeepAbove(true) == nil }) || <-done {
				return
			}
		}
	}()
}

// controlOnly reports whether s is made of C0 and DEL control characters other than tab, line
// feed and carriage return: what a layout produces for Ctrl plus a letter, never text to insert.
func controlOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == '\t' || r == '\n' || r == '\r' || !(r < 0x20 || r == 0x7f) {
			return false
		}
	}
	return true
}
