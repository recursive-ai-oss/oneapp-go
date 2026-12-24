package oneapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"recursiveai.org/go/oneapp/internal/present"
	"recursiveai.org/go/oneplatform"
	"recursiveai.org/go/onerender"
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// AccessibilityMode says whether windows serve their accessibility tree.
type AccessibilityMode uint8

// The accessibility modes.
const (
	// AccessibilityAuto serves the tree when the session has an accessibility
	// service (the default).
	AccessibilityAuto AccessibilityMode = iota
	// AccessibilityOn requires the service: Run reports an error when there is none.
	AccessibilityOn
	// AccessibilityOff never connects.
	AccessibilityOff
)

// Scrollbars chooses how overflow shows.
type Scrollbars uint8

// The scrollbar styles.
const (
	// ScrollbarsHidden draws no bars and takes no room (overlay scrolling); the default.
	ScrollbarsHidden Scrollbars = iota
	// ScrollbarsClassic takes room for bars in layout and draws them.
	ScrollbarsClassic
)

// PresenterKind chooses how a window's pixels are drawn.
type PresenterKind uint8

// The presenters.
const (
	// PresenterAuto uses the GPU when a device exists and the CPU otherwise.
	PresenterAuto PresenterKind = iota
	// PresenterCPU always rasterizes on the CPU.
	PresenterCPU
	// PresenterGPU is what a window drawn by a graphics device reports; asked
	// for, it is PresenterAuto.
	PresenterGPU
	// PresenterNone is what a window with no screen reports.
	PresenterNone
)

// String returns "auto", "cpu", "gpu" or "none".
func (k PresenterKind) String() string {
	switch k {
	case PresenterCPU:
		return string(present.CPU)
	case PresenterGPU:
		return string(present.GPU)
	case PresenterNone:
		return string(present.None)
	}
	return "auto"
}

func presenterKind(k present.Kind) PresenterKind {
	switch k {
	case present.CPU:
		return PresenterCPU
	case present.GPU:
		return PresenterGPU
	}
	return PresenterNone
}

// Decorations asks for a kind of window frame.
type Decorations uint8

// The decoration preferences.
const (
	// DecorationsAuto lets the window system draw the frame (server-side where offered).
	DecorationsAuto Decorations = iota
	// DecorationsNone draws no frame at all. The page draws its own title bar:
	// an element with the CSS app-region: drag moves the window, and a double
	// click there maximizes it. The edges still resize it.
	DecorationsNone
	// DecorationsClient asks for a frame drawn by the app's own toolkit.
	DecorationsClient
)

// Role is what a window is for.
type Role string

// The window roles.
const (
	RoleToplevel Role = "toplevel"
	RoleDialog   Role = "dialog"
	RoleOverlay  Role = "overlay"
	RolePopup    Role = "popup"
)

// config holds what the options of an App and of its windows set. The zero value
// is a 960 x 720 window titled with the app id.
type config struct {
	// projectErr is why WithProject could not read its text.
	projectErr error

	// ColorScheme, Zoom, NoZoomShortcuts, NoTextScale and IdleTrim are set
	// by the options of the same names.
	ColorScheme                  ColorScheme
	Zoom                         float64
	NoZoomShortcuts, NoTextScale bool
	IdleTrim                     time.Duration

	ID, Title, DisplayName string
	Width, Height          int
	MinWidth, MinHeight    int
	MaxWidth, MaxHeight    int
	NotResizable           bool
	Decorations            Decorations
	Root                   func() oneui.Component
	HTML                   string
	Setup                  func(Page)
	BeforeFrame            func(*Window)
	KeepAbove              bool
	KeepAlive              bool // the app keeps running with no window (tray)
	StartHidden            bool // Start opens no window; ShowMainWindow opens it
	Single                 bool
	NoActivate             bool // a later launch does not raise the window (single instance)
	KeepHiddenOnReopen     bool // a Dock click shows no hidden window
	Headless               bool
	Harness                string
	Accessibility          AccessibilityMode
	Scrollbars             Scrollbars
	Presenter              PresenterKind
	Fonts                  [][]byte
	FontFiles              []string
	IconFile               string
	Icon                   []byte
	BaseURL                string
	Stylesheets            func(url string) ([]byte, bool)
	Assets                 fs.FS
	DocumentRule           func(DocumentRequest) DocumentAnswer
	// Fetcher loads network addresses; see WithFetcher.
	Fetcher          Fetcher
	Hook             ElementHook
	OnCloseRequested func(*Window) bool
	Updater          Updater
	OnDocument       func(*App, Document)
	Viewer           DocumentViewer
	DocumentSource   func(address string) ([]byte, bool)
	NotMain          bool
	OnClosed         func(*Window) // called once a window is closed

	NoContextMenu bool
	// headlessMenus gives a headless app system menus, for tests.
	headlessMenus      bool
	NoSpellcheck       bool
	SpellcheckLanguage string
	NoSystemFonts      bool
	SystemFontFolders  []string
	integration        integrationConfig
	windows            windowsConfig
	desktopSpec        desktopConfig
	formTheme          onerender.FormTheme

	// The window's own: its kind, its place on the desktop and its choices
	// over the app's.
	role    Role
	parent  *Window
	overlay *OverlayOptions
	popup   *PopupOptions

	openState    WindowState
	at, centered bool
	atX, atY     int
	placementID  string

	zoom        float64
	scheme      ColorScheme
	zoomKeys    *bool
	findKey     *bool
	followText  *bool
	printKey    *bool
	transparent bool
}

// Option configures an app; New and Run take them.
type Option interface{ applyApp(*config) }

// WindowOption configures a window; NewWindow takes them. Every WindowOption is
// also an Option: given to New or Run it configures the main window, or, where
// it says so, sets the choice for every window.
type WindowOption interface {
	Option
	applyWindow(*config)
}

type appOption func(*config)

func (o appOption) applyApp(c *config) { o(c) }

type windowOption func(*config)

func (o windowOption) applyApp(c *config)    { o(c) }
func (o windowOption) applyWindow(c *config) { o(c) }

// scopedOption is a window option that means the app's choice when given to New.
type scopedOption struct{ app, window func(*config) }

func (o scopedOption) applyApp(c *config)    { o.app(c) }
func (o scopedOption) applyWindow(c *config) { o.window(c) }

// WithID sets the application id: the window class (Wayland app_id, X11
// WM_CLASS) and the desktop entry's name. It is a reverse-DNS name such as
// "org.example.notes".
func WithID(id string) Option { return appOption(func(c *config) { c.ID = id }) }

// WithProject takes the application id from the text of the project's
// oneapp.json, which the program embeds, so the id is written once for the
// program and its packages. A later [WithID] replaces it. New fails when the
// text is not a JSON object with an "id".
func WithProject(oneappJSON []byte) Option {
	var p struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(oneappJSON, &p)
	if err == nil && p.ID == "" {
		err = errors.New(`no "id"`)
	}
	return appOption(func(c *config) {
		if err != nil {
			c.projectErr = fmt.Errorf("oneapp: oneapp.json: %w", err)
			return
		}
		c.ID = p.ID
	})
}

// WithTitle sets the window's title. The default, and that of a window opened
// without one, is the title given to New, else the id.
func WithTitle(t string) WindowOption { return windowOption(func(c *config) { c.Title = t }) }

// WithDisplayName names the display to connect to: an X display such as ":1" or a
// Wayland socket name. A name that is not there falls back to the environment's
// display. The default is the environment's.
func WithDisplayName(n string) Option { return appOption(func(c *config) { c.DisplayName = n }) }

// WithSize sets the window's content size in logical pixels, so a window is the
// same apparent size on every screen. The default is 960 x 720 for the main
// window and 480 x 320 for others.
func WithSize(w, h int) WindowOption {
	return windowOption(func(c *config) { c.Width, c.Height = w, h })
}

// ErrIcon is returned (wrapped) when the window icon cannot be read or decoded.
var ErrIcon = errors.New("oneapp: invalid window icon")

// WithMaxSize sets the largest content size, in logical pixels; 0 is no limit.
func WithMaxSize(w, h int) WindowOption {
	return windowOption(func(c *config) { c.MaxWidth, c.MaxHeight = w, h })
}

// WithMinSize sets the smallest content size, in logical pixels; 0 is no limit.
func WithMinSize(w, h int) WindowOption {
	return windowOption(func(c *config) { c.MinWidth, c.MinHeight = w, h })
}

// WithResizable says whether the person can resize the window. On by default.
func WithResizable(on bool) WindowOption {
	return windowOption(func(c *config) { c.NotResizable = !on })
}

// WithDecorations sets the frame the window asks for.
func WithDecorations(d Decorations) WindowOption {
	return windowOption(func(c *config) { c.Decorations = d })
}

// WithRoot sets the component the window mounts; make is called once on the UI goroutine.
func WithRoot(make func() oneui.Component) WindowOption {
	return windowOption(func(c *config) { c.Root = make })
}

// WithHTML sets the window's page to a complete HTML document.
func WithHTML(html string) WindowOption { return windowOption(func(c *config) { c.HTML = html }) }

// WithSetup runs fn when each window's page exists, before its first frame:
// the place for a library that brings its own document model to attach.
func WithSetup(fn func(Page)) WindowOption { return windowOption(func(c *config) { c.Setup = fn }) }

// WithBeforeFrame runs fn once per frame a window draws, before it paints.
func WithBeforeFrame(fn func(*Window)) WindowOption {
	return windowOption(func(c *config) { c.BeforeFrame = fn })
}

// WithKeepAbove keeps the window above ordinary windows. Off by default.
func WithKeepAbove(on bool) WindowOption {
	return windowOption(func(c *config) { c.KeepAbove = on })
}

// WithKeepAlive makes the app keep running after its last window closes,
// until Quit (a tray application). A window that is closed is gone with its
// page; App.ShowMainWindow opens a new one. Prefer App.ShowTray, which keeps
// the app running only while its tray icon exists, so an app in a session
// with no tray never runs with nothing to click.
// Off by default.
func WithKeepAlive(on bool) Option {
	return appOption(func(c *config) { c.KeepAlive = on })
}

// WithStartHidden starts the app without opening its main window, as when a
// session starts it at login to live in the tray. It implies WithKeepAlive. The
// window opens on App.ShowMainWindow, on a later launch of a single-instance
// app, or from the tray icon made with App.ShowTray.
// Off by default.
func WithStartHidden(on bool) Option {
	return appOption(func(c *config) { c.StartHidden, c.KeepAlive = on, c.KeepAlive || on })
}

// WithSingleInstance lets one copy of the app run per session; a second
// start hands its arguments to the first and exits.
// Off by default.
func WithSingleInstance(on bool) Option {
	return appOption(func(c *config) { c.Single = on })
}

// WithHeadless runs with no window system: windows are values, input comes
// from the harness and captures are rasterized.
// Off by default.
func WithHeadless(on bool) Option {
	return appOption(func(c *config) { c.Headless = on })
}

// WithHarness starts the MCP listener at an address ("unix:auto", "unix:PATH",
// "tcp:PORT"); the environment variable ONEAPP_HARNESS is read when it is not
// set. Builds without the debug tag have no listener and ignore both.
func WithHarness(addr string) Option { return appOption(func(c *config) { c.Harness = addr }) }

// WithAccessibility chooses how windows serve their accessibility tree.
func WithAccessibility(m AccessibilityMode) Option {
	return appOption(func(c *config) { c.Accessibility = m })
}

// WithScrollbars chooses the scrollbar style.
func WithScrollbars(s Scrollbars) WindowOption {
	return windowOption(func(c *config) { c.Scrollbars = s })
}

// WithPresenter chooses how pixels are drawn.
func WithPresenter(p PresenterKind) Option { return appOption(func(c *config) { c.Presenter = p }) }

// WithFont registers a font file's bytes for the pages' text, ahead of the built-in set.
func WithFont(data []byte) Option {
	return appOption(func(c *config) { c.Fonts = append(c.Fonts, data) })
}

// WithFontFile registers a font read from a file.
func WithFontFile(path string) Option {
	return appOption(func(c *config) { c.FontFiles = append(c.FontFiles, path) })
}

// WithIconFile sets the window icon from an image file (PNG).
func WithIconFile(path string) WindowOption {
	return windowOption(func(c *config) { c.IconFile = path })
}

// WithIcon sets the window icon from encoded image bytes (PNG).
func WithIcon(b []byte) WindowOption { return windowOption(func(c *config) { c.Icon = b }) }

// WithBaseURL sets the address relative references in pages resolve against.
func WithBaseURL(u string) WindowOption { return windowOption(func(c *config) { c.BaseURL = u }) }

// WithResources sets the function that supplies linked style sheets, images
// and fonts by absolute address; it runs on the UI goroutine.
//
// A reference in a page is resolved against the page's base address (see
// [WithBaseURL]) and then asked for, in this order, of [WithAssets], of this
// function, of the file system (a file: address, or a relative one in the
// app's resource folder) and, for http and https, of [WithFetcher]. The
// documents of frames are asked of [WithDocumentSource] first.
func WithResources(fn func(url string) ([]byte, bool)) Option {
	return appOption(func(c *config) { c.Stylesheets = fn })
}

// WithAssets serves the files a page names by relative address (img src, style
// sheets, fonts) from fsys, so an app can carry them in its own binary:
//
//	//go:embed images
//	var images embed.FS
//	... oneapp.WithAssets(images)
//
// An address fsys does not hold is looked up as without it.
func WithAssets(fsys fs.FS) Option { return appOption(func(c *config) { c.Assets = fsys }) }

// WithElementHook sets the receiver of custom element traffic.
func WithElementHook(h ElementHook) WindowOption {
	return windowOption(func(c *config) { c.Hook = h })
}

// WithCloseRequested sets a function called when the user or the system asks
// a window to close; returning false keeps it open.
func WithCloseRequested(fn func(*Window) bool) WindowOption {
	return windowOption(func(c *config) { c.OnCloseRequested = fn })
}

// Anchor is a set of the edges of a display.
type Anchor = oneplatform.OverlayAnchors

// The edges.
const (
	AnchorTop    = oneplatform.AnchorTop
	AnchorBottom = oneplatform.AnchorBottom
	AnchorLeft   = oneplatform.AnchorLeft
	AnchorRight  = oneplatform.AnchorRight
)

// OverlayOptions place an overlay window against screen edges.
type OverlayOptions struct {
	// Anchors are the edges the overlay sticks to, joined with |.
	Anchors Anchor
	// Margin is the distance from the anchored edges, logical pixels.
	Margin int
	// ClickThrough lets pointer input fall to the windows beneath.
	ClickThrough bool
	// Namespace names the overlay's purpose to the compositor.
	Namespace string
	// FallbackToToplevel opens an ordinary window where overlays do not exist.
	FallbackToToplevel bool
}

// PopupOptions place a popup menu against a rectangle of its parent.
type PopupOptions struct {
	// Anchor is the rectangle in the parent's content, in CSS pixels.
	Anchor changeset.Rect
	// Grab makes the popup take input until dismissed.
	Grab bool
}

// WithActivation says whether a later launch of a single-instance app raises the
// running copy's window. On by default; off, the launch is still counted and
// reported to the OnActivation hook.
func WithActivation(on bool) Option {
	return appOption(func(c *config) { c.NoActivate = !on })
}

// WithShowWindowOnReopen says whether a click on the Dock icon of a macOS app
// with no window on screen shows the window that was hidden last. On by
// default; a menu-bar app turns it off and decides in an App.OnReopen function.
// Minimized windows are brought back by the system either way.
func WithShowWindowOnReopen(on bool) Option {
	return appOption(func(c *config) { c.KeepHiddenOnReopen = !on })
}

// reloadSource is the package of components a development build reloads.
type reloadSource struct {
	importPath string
	components map[string]func() oneui.Component
}

var registeredReload *reloadSource

// RegisterReload names the program's own components, so that a development
// build (the tags oneapp_debug and oneui_reload, which `oneapp run` sets)
// applies a saved template or stylesheet to the running windows. Do not call
// it yourself: `oneapp generate` writes the call, in reload_oneapp.go, for
// package main. importPath is that package's import path and components
// creates each of its components by type name. A later call replaces an
// earlier one. Call it from init.
//
// The sources are read from the folder the ONEAPP_SOURCES environment variable
// names, and ONEAPP_LIBRARIES (comma-separated import-path=folder pairs) names
// those of the component packages the templates use. `oneapp run` sets both;
// without the first, reload stays off.
func RegisterReload(importPath string, components map[string]func() oneui.Component) {
	registeredReload = &reloadSource{importPath, components}
}

// FormTheme is the look of the controls a page does not style.
type FormTheme uint8

// The form themes.
const (
	FormThemeDesktop FormTheme = iota // a desktop browser's controls (the zero value)
	FormThemeAndroid                  // Chrome for Android's
	FormThemeIOS                      // Safari on iOS's
)

// WithFormTheme chooses the look of controls a page did not style, in place of
// the desktop's.
func WithFormTheme(t FormTheme) WindowOption {
	return windowOption(func(c *config) { c.formTheme = onerender.FormTheme(t) })
}

// WithMainWindow says whether closing the window, as the last such window, ends
// the app. On by default for the main window and every toplevel; dialogs,
// popups and overlays opened with NewWindow never do.
func WithMainWindow(on bool) WindowOption {
	return windowOption(func(c *config) { c.NotMain = !on })
}

// WithOnClosed sets a function called on the UI goroutine once the window is
// closed, whether by the person, by Close or with its app.
func WithOnClosed(fn func(*Window)) WindowOption {
	return windowOption(func(c *config) { c.OnClosed = fn })
}

// WithDialogParent makes the window a dialog of parent: it stays above it and closes
// with it.
func WithDialogParent(parent *Window) WindowOption {
	return windowOption(func(c *config) { c.role, c.parent = RoleDialog, parent })
}

// WithOverlay makes the window an overlay.
func WithOverlay(o OverlayOptions) WindowOption {
	return windowOption(func(c *config) { c.role, c.overlay = RoleOverlay, &o })
}

// WithPopup makes the window a popup of parent.
func WithPopup(parent *Window, p PopupOptions) WindowOption {
	return windowOption(func(c *config) { c.role, c.parent, c.popup = RolePopup, parent, &p })
}
