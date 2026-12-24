// Package inspect reads and drives a running app for tests (package oneapptest)
// and the development sample. Package oneapp sets its functions; each takes the
// *oneapp.App or *oneapp.Window it asks about.
package inspect

// Taskbar is what a window asked its taskbar button to show.
type Taskbar struct {
	// Progress is a oneapp.ProgressState.
	Progress uint8
	Fraction float64
	Badge    int
}

var (
	// Activations counts the later launches a single-instance app received
	// and how often raising its window failed.
	Activations func(app any) (launches, failures int)
	// ActivationError is why the last of those failed, or nil.
	ActivationError func(app any) error
	// SimulatedServices reports whether the app keeps desktop requests in
	// memory.
	SimulatedServices func(app any) bool
	// InLoop reports whether the caller runs inside a turn of the loop.
	InLoop func(app any) bool
	// SkippedFonts lists the added fonts that could not be loaded.
	SkippedFonts func(app any) []int
	// OpenedURLs are the addresses a headless app was asked to open.
	OpenedURLs func(app any) []string

	// Settle runs the loop until the app has nothing left to do.
	Settle func(app any)
	// Click clicks the first element matching selector, as a person would.
	Click func(window any, selector string) error
	// Type clicks a field and types at the end of its text.
	Type func(window any, selector, text string) error
	// Press presses a key or a shortcut.
	Press func(window any, keys string) error
	// TextOf is what the element shows: a field's value, else its text.
	TextOf func(window any, selector string) (string, bool)
	// BoundsOf is the element's border box in device pixels of the window.
	BoundsOf func(window any, selector string) (x, y, w, h float64, ok bool)
	// Notifications are those a headless app has up, as a []oneapp.Notification.
	Notifications func(app any) any
	// PageCapture renders a page to an *image.NRGBA; setup is nil or a
	// func(oneapp.Page).
	PageCapture func(html string, width, height int, scale float64, setup any) (any, error)

	// PageCreations counts the pages a window made.
	PageCreations func(window any) int
	// PresentedFrames counts the frames a window put on screen.
	PresentedFrames func(window any) int
	// HasRoot reports whether a window was opened with a root component.
	HasRoot func(window any) bool
	// TaskbarStatus is what a window last asked of its taskbar button.
	TaskbarStatus func(window any) Taskbar
)
