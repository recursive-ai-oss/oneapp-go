package oneapp

import (
	"encoding/json"

	"recursiveai.org/go/oneapp/internal/inspect"
)

func init() {
	inspect.Settle = func(v any) { v.(*App).settle() }
	inspect.Click = func(v any, sel string) error { return v.(*Window).clickOn(sel) }
	inspect.Type = func(v any, sel, text string) error { return v.(*Window).typeInto(sel, text) }
	inspect.Press = func(v any, keys string) error { return v.(*Window).pressChord(keys, 1) }
	inspect.TextOf = func(v any, sel string) (string, bool) { return v.(*Window).shownText(sel) }
	inspect.BoundsOf = func(v any, sel string) (float64, float64, float64, float64, bool) {
		r, ok := v.(*Window).boundsOf(sel)
		return r.X, r.Y, r.Width, r.Height, ok
	}
	inspect.Notifications = func(v any) any { return v.(*App).notificationsUp() }
	inspect.PageCapture = func(html string, width, height int, scale float64, setup any) (any, error) {
		f, _ := setup.(func(Page))
		return pageCapture(html, width, height, scale, f)
	}
	inspect.Activations = func(v any) (int, int) { a := v.(*App); return a.activations, a.activationFailures }
	inspect.ActivationError = func(v any) error { return v.(*App).activationErr }
	inspect.SimulatedServices = func(v any) bool { return v.(*App).simulatedServices() }
	inspect.InLoop = func(v any) bool { return v.(*App).inLoop }
	inspect.SkippedFonts = func(v any) []int { return append([]int(nil), v.(*App).skippedFonts...) }
	inspect.OpenedURLs = func(v any) []string { return v.(*App).openedURLs() }
	inspect.PageCreations = func(v any) int { return v.(*Window).pageCreations }
	inspect.PresentedFrames = func(v any) int { return v.(*Window).frames }
	inspect.HasRoot = func(v any) bool { return v.(*Window).spec.Root != nil }
	inspect.TaskbarStatus = func(v any) inspect.Taskbar {
		t := v.(*Window).taskbar
		return inspect.Taskbar{Progress: uint8(t.Progress), Fraction: t.Fraction, Badge: t.Badge}
	}
}

// clickOn is the harness's click on a selector: the element is scrolled into
// view and must be shown and not covered.
func (w *Window) clickOn(selector string) error {
	q, _ := json.Marshal(selector)
	x, y, _, err := (&call{app: w.app, win: w, args: map[string]json.RawMessage{"selector": q}}).target()
	if err != nil {
		return err
	}
	w.click(x, y)
	w.app.settle()
	return nil
}

func (w *Window) typeInto(selector, text string) error {
	if err := w.clickOn(selector); err != nil {
		return err
	}
	if !isTextFocus(w) && !w.dateFocused() {
		return vErr(codeNoFocus, "%s takes no text", selector)
	}
	// The click put the caret where it landed.
	if err := w.pressChord("End", 1); err != nil {
		return err
	}
	w.injector().Text(w.plat, text)
	w.app.settle()
	return nil
}

func (w *Window) shownText(selector string) (string, bool) {
	n, err := w.doc.Ref().Query(selector)
	if err != nil || n == nil {
		return "", false
	}
	switch n.Tag() {
	case "input", "textarea", "select":
		if st, ok := w.doc.Page().State(w.doc.PageID(n.ID())); ok {
			return st.Value, true
		}
	}
	return n.TextContent(), true
}

func (a *App) notificationsUp() (out []Notification) {
	if a.standShell == nil {
		return nil
	}
	a.notices.mu.Lock()
	defer a.notices.mu.Unlock()
	for _, n := range a.standShell.Notifications() {
		if m, ok := a.notices.shown[n.ID]; ok {
			out = append(out, m)
		}
	}
	return out
}
