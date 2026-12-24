package oneapp

import (
	"context"
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"recursiveai.org/go/oneplatform/a11y"
	"recursiveai.org/go/oneplatform/dbus"
	"recursiveai.org/go/oneui/dom"
)

// a11yState is the app-wide accessibility state the harness reports: state is
// "off", "active", "waiting" or "unavailable" and reason says why ("Disabled",
// "NotRequested", "NoSessionBus", "NoAccessibilityBus", "ConnectionFailed",
// "ConnectionLost", "NoWindowSystem").
type a11yState struct {
	state  string
	reason string
	detail string
}

// AccessibilityState says what assistive technology can reach.
type AccessibilityState string

// The states [App.Accessibility] reports.
const (
	AccessibilityDisabled    AccessibilityState = "off"
	AccessibilityActive      AccessibilityState = "active"
	AccessibilityWaiting     AccessibilityState = "waiting" // the desktop has not asked yet
	AccessibilityUnavailable AccessibilityState = "unavailable"
)

// Accessibility reports the app's accessibility state, with the reason for it
// ("" when there is none).
func (a *App) Accessibility() (state AccessibilityState, reason string) {
	st := a.accessibilityState()
	return AccessibilityState(st.state), st.reason
}

// accessibilityState folds what the bridges report into the app's state.
func (a *App) accessibilityState() a11yState {
	st := a.a11y
	if st.state == "unavailable" || st.state == "off" {
		return st
	}
	if a.a11yWatch != nil {
		select {
		case <-a.a11yWatch.Done():
			return a11yState{state: "unavailable", reason: "ConnectionLost"}
		default:
		}
	}
	for _, w := range a.windows {
		if w.bridge != nil && !w.closed {
			if w.bridge.Active() {
				return a11yState{state: "active"}
			}
			return a11yState{state: "waiting", reason: "NotRequested"}
		}
	}
	return st
}

// startAccessibility decides, before any window opens, whether the app serves
// accessibility trees at all, and finds out why not when it cannot: the session
// bus, the accessibility bus and the connection to it are each tried in turn.
func (a *App) startAccessibility() error {
	switch {
	case a.cfg.Accessibility == AccessibilityOff:
		a.a11y = a11yState{state: "off", reason: "Disabled"}
	case a.cfg.Headless:
		a.a11y = a11yState{state: "unavailable", reason: "NoWindowSystem"}
		if a.cfg.Accessibility == AccessibilityOn {
			return errors.New("oneapp: accessibility was required but the headless backend has no accessibility service")
		}
	case runtime.GOOS == "windows" || runtime.GOOS == "darwin":
		// UI Automation and NSAccessibility have no bus to probe: each window
		// offers its tree, and the state turns active when a client first asks
		// for it.
		a.a11y = a11yState{state: "waiting", reason: "NotRequested"}
	default:
		a.probeAccessibilityBus()
		if a.a11y.state == "unavailable" && a.cfg.Accessibility == AccessibilityOn {
			// Required but unreachable: the app still runs; the state says why.
			return nil
		}
	}
	return nil
}

// probeAccessibilityBus walks the AT-SPI2 connection steps (org.a11y.Bus on the
// session bus, then the bus it names) and keeps the last connection to watch
// for the service going away.
func (a *App) probeAccessibilityBus() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sess, err := dbus.DialSession(ctx)
	if err != nil {
		a.a11y = a11yState{state: "unavailable", reason: "NoSessionBus", detail: err.Error()}
		return
	}
	defer sess.Close()
	m, err := sess.Object("org.a11y.Bus", "/org/a11y/bus").Call(ctx, "org.a11y.Bus.GetAddress")
	var addr string
	if err == nil {
		err = m.Store(&addr)
	}
	if err != nil || addr == "" {
		a.a11y = a11yState{state: "unavailable", reason: "NoAccessibilityBus"}
		if err != nil {
			a.a11y.detail = err.Error()
		}
		return
	}
	if a.cfg.Accessibility != AccessibilityOn && !a11yWanted(ctx, sess) {
		// Nobody asked for assistive technology; the bridge registers when
		// the desktop switches it on (org.a11y.Status).
		a.a11y = a11yState{state: "waiting", reason: "NotRequested"}
		return
	}
	c, err := dbus.Dial(ctx, addr)
	if err != nil {
		a.a11y = a11yState{state: "unavailable", reason: "ConnectionFailed", detail: err.Error()}
		return
	}
	a.a11yWatch = c
	a.a11y = a11yState{state: "waiting", reason: "NotRequested"}
}

// a11yWanted reads org.a11y.Status: assistive technology is wanted when the
// desktop's accessibility switch or its screen-reader switch is on.
func a11yWanted(ctx context.Context, sess *dbus.Conn) bool {
	obj := sess.Object("org.a11y.Bus", "/org/a11y/bus")
	for _, prop := range []string{"IsEnabled", "ScreenReaderEnabled"} {
		m, err := obj.Call(ctx, "org.freedesktop.DBus.Properties.Get", "org.a11y.Status", prop)
		if err != nil {
			continue
		}
		var v dbus.Variant
		if m.Store(&v) == nil {
			if on, ok := v.Value.(bool); ok && on {
				return true
			}
		}
	}
	return false
}

// snapshot is an immutable copy of the accessibility tree: the bridge reads it
// from its own goroutines while the UI goroutine goes on changing the page.
type snapshot struct {
	nodes map[a11y.NodeID]a11y.Node
	focus a11y.NodeID
	root  a11y.NodeID
	live  []liveRegion
}

type provider struct {
	mu   sync.Mutex
	snap *snapshot
	do   func(func())
	// act carries out an action in the provider's own window.
	act func(a11y.NodeID, a11y.Action, a11y.ActionArgs) bool
}

func (p *provider) get() *snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snap
}

func (p *provider) Root() a11y.NodeID {
	if s := p.get(); s != nil { // the root never changes
		return s.root
	}
	return 1
}

func (p *provider) Node(id a11y.NodeID) (a11y.Node, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.snap
	if s == nil {
		if id == 1 {
			return a11y.Node{ID: 1, Role: a11y.RoleDocument}, true
		}
		return a11y.Node{}, false
	}
	return s.node(id)
}

func (p *provider) Focused() a11y.NodeID {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s := p.snap; s != nil {
		return s.focus
	}
	return 0
}

func (p *provider) HitTest(x, y float64) a11y.NodeID {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.snap
	if s == nil {
		return 0
	}
	best, bestArea := a11y.NodeID(0), 1e18
	for id, n := range s.nodes {
		if n.Bounds.Contains(x, y) {
			if a := n.Bounds.Width * n.Bounds.Height; (a < bestArea || a == bestArea && id < best) && id != s.root {
				best, bestArea = id, a
			}
		}
	}
	return best
}

func (p *provider) Perform(id a11y.NodeID, action a11y.Action, args a11y.ActionArgs) bool {
	p.do(func() { p.act(id, action, args) })
	return true
}

func roleOf(n *dom.AXNode) a11y.Role {
	r := n.Role
	switch r {
	case "button":
		if n.States.Pressed != dom.Unset {
			return a11y.RoleToggleButton
		}
		return a11y.RoleButton
	case "textbox":
		if n.Node != nil && (n.Node.Tag() == "textarea" || isEditingHost(n.Node) || attr(n.Node, "aria-multiline") == "true") {
			return a11y.RoleTextArea
		}
		return a11y.RoleTextField
	}
	if v, ok := roleTable[r]; ok {
		return v
	}
	return a11y.RoleGeneric
}

var roleTable = map[string]a11y.Role{
	"alert": a11y.RoleAlert, "alertdialog": a11y.RoleAlertDialog, "article": a11y.RoleArticle, "banner": a11y.RoleBanner,
	"cell": a11y.RoleCell, "gridcell": a11y.RoleCell, "checkbox": a11y.RoleCheckBox, "columnheader": a11y.RoleColumnHeader,
	"combobox": a11y.RoleComboBox, "complementary": a11y.RoleComplementary, "contentinfo": a11y.RoleContentInfo,
	"dialog": a11y.RoleDialog, "document": a11y.RoleDocument, "form": a11y.RoleForm, "group": a11y.RoleGroup,
	"heading": a11y.RoleHeading, "img": a11y.RoleImage, "link": a11y.RoleLink, "list": a11y.RoleList, "listbox": a11y.RoleListBox,
	"listitem": a11y.RoleListItem, "main": a11y.RoleMain, "menu": a11y.RoleMenu, "menubar": a11y.RoleMenuBar,
	"menuitem": a11y.RoleMenuItem, "menuitemcheckbox": a11y.RoleMenuItemCheckBox, "menuitemradio": a11y.RoleMenuItemRadio,
	"meter": a11y.RoleMeter, "navigation": a11y.RoleNavigation, "option": a11y.RoleOption, "paragraph": a11y.RoleParagraph,
	"progressbar": a11y.RoleProgressBar, "radio": a11y.RoleRadioButton, "radiogroup": a11y.RoleRadioGroup, "region": a11y.RoleRegion,
	"row": a11y.RoleRow, "rowheader": a11y.RoleRowHeader, "scrollbar": a11y.RoleScrollBar, "search": a11y.RoleSearch,
	"searchbox": a11y.RoleSearchField, "separator": a11y.RoleSeparator, "slider": a11y.RoleSlider, "spinbutton": a11y.RoleSpinButton,
	"status": a11y.RoleStatus, "switch": a11y.RoleSwitch, "tab": a11y.RoleTab, "table": a11y.RoleTable, "grid": a11y.RoleTable,
	"tablist": a11y.RoleTabList, "tabpanel": a11y.RoleTabPanel, "toolbar": a11y.RoleToolbar, "tooltip": a11y.RoleTooltip,
	"tree": a11y.RoleTree, "treeitem": a11y.RoleTreeItem, "text": a11y.RoleStaticText,
}

// scrollOnly is the actions of a node that can only be scrolled to, shared by
// all of them and never written to.
var scrollOnly = []a11y.Action{a11y.ActionScrollIntoView}

// isStaticText reports whether a node of the role is read as text.
func isStaticText(r a11y.Role) bool {
	return r == a11y.RoleHeading || r == a11y.RoleParagraph || r == a11y.RoleStaticText
}

// nativeNumber reports whether the element is a control whose value is a
// number an assistive technology may set.
func nativeNumber(n *dom.Node) bool {
	t := strings.ToLower(attr(n, "type"))
	return n.Tag() == "input" && (t == "range" || t == "number")
}

// isEditingHost reports whether the element is made editable by its
// contenteditable attribute (HTML, editing host).
func isEditingHost(n *dom.Node) bool {
	v, ok := n.Attr("contenteditable")
	return ok && (v == "" || strings.EqualFold(v, "true") || strings.EqualFold(v, "plaintext-only"))
}

func tri(t dom.Tri) (set, on bool) { return t != dom.Unset, t == dom.True }

// buildSnapshot builds the whole tree, afresh. UI goroutine only.
func (w *Window) buildSnapshot() *snapshot { return newAXTree(w).s }

// attachA11y connects a new window, dialogs and popups included, to the accessibility service unless the app
// turned it off. The tree is built only while assistive technology is attached.
func (w *Window) attachA11y() {
	a := w.app
	if a.cfg.Accessibility == AccessibilityOff || a.cfg.Headless || a.a11y.state == "unavailable" {
		return
	}
	p := &provider{do: func(f func()) { a.Post(f) }, act: w.performAction}
	opts := []a11y.Option{
		a11y.WithTitle(w.title),
		a11y.WithActivationHandler(func(active bool) {
			// UI Automation and NSAccessibility call on the window's own thread
			// and want the answer now; AT-SPI2 calls from a goroutine of its own.
			if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
				w.a11yActivated(p, active)
			} else {
				a.Post(func() { w.a11yActivated(p, active) })
			}
		}),
	}
	// The accessible application is named for the app, as a screen reader lists it.
	opts = append(opts, a11y.WithAppName(a.cfg.Title))
	if a.cfg.Accessibility == AccessibilityOn {
		opts = append(opts, a11y.WithAlwaysRegister(true))
	}
	br, err := w.plat.Accessibility(context.Background(), p, opts...)
	if err != nil {
		// A dialog or popup the system cannot serve says nothing about the app.
		if w.role != RoleToplevel {
			return
		}
		if a.a11y.state == "waiting" && runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
			return // not wanted yet: nothing to report
		}
		reason := "ConnectionFailed"
		if errors.Is(err, a11y.ErrUnavailable) {
			reason = "NoAccessibilityBus"
		}
		a.a11y = a11yState{state: "unavailable", reason: reason, detail: err.Error()}
		return
	}
	w.bridge = br
	w.prov = p
	if br.Active() {
		w.a11yActivated(p, true)
	}
}

// a11yActivated builds the tree when assistive technology starts to ask for
// it, and drops it when it stops. Until then the app does none of that work.
func (w *Window) a11yActivated(p *provider, active bool) {
	if w.closed {
		return
	}
	w.a11yDirty, w.live = true, nil
	w.dropTree()
	if !active {
		p.mu.Lock()
		p.snap = nil
		p.mu.Unlock()
		return
	}
	w.refreshSnapshot(p)
	// What the live regions say now is not news.
	if w.bridge != nil {
		w.announceLive(p.get().live)
	}
}

// refreshSnapshot brings the served tree up to the page and returns what to
// tell assistive technology of it.
func (w *Window) refreshSnapshot(p *provider) []a11y.Notification {
	if p == nil || !w.a11yDirty {
		return nil
	}
	w.a11yDirty = false
	if t := w.ax; t != nil && t.s == p.get() {
		// The bridge reads from its own goroutines while nodes are replaced.
		p.mu.Lock()
		ok := t.update()
		p.mu.Unlock()
		if ok {
			return t.changes()
		}
	}
	old := p.get()
	w.dropTree()
	w.ax = newAXTree(w)
	w.ax.observe()
	p.mu.Lock()
	p.snap = w.ax.s
	p.mu.Unlock()
	if old == nil {
		return nil
	}
	return changesBetween(old, w.ax.s)
}

// dropTree forgets the kept tree; the next refresh builds it whole.
func (w *Window) dropTree() {
	if w.ax != nil {
		w.ax.doc.Observe(nil)
		w.ax = nil
	}
}

// notifyA11y refreshes the served tree after a frame and reports what changed
// in it, while a screen reader is attached.
func (w *Window) notifyA11y() {
	if w.bridge == nil || w.prov == nil || !w.a11yDirty || !w.bridge.Active() {
		return
	}
	for _, n := range w.refreshSnapshot(w.prov) {
		w.bridge.Notify(n)
	}
	w.announceLive(w.prov.get().live)
}

// actionsOf lists what an enabled element can be asked to do.
func (w *Window) actionsOf(out *a11y.Node, n *dom.Node, focusable bool) (actions []a11y.Action) {
	// Press-capable roles expose the press action alone (WAI-ARIA: focusing is
	// not an action of a button). The options of a list named by
	// aria-activedescendant take no focus and are pressed all the same.
	switch out.Role {
	case a11y.RoleButton, a11y.RoleLink, a11y.RoleCheckBox, a11y.RoleSwitch, a11y.RoleRadioButton, a11y.RoleTab,
		a11y.RoleMenuItem, a11y.RoleToggleButton, a11y.RoleMenuItemCheckBox, a11y.RoleMenuItemRadio, a11y.RoleOption,
		a11y.RoleMenuButton, a11y.RoleComboBox, a11y.RoleTreeItem:
		actions = []a11y.Action{a11y.ActionPress}
	default:
		if focusable {
			actions = []a11y.Action{a11y.ActionFocus}
		}
	}
	// AT-SPI has no calls for these: there a client presses and types.
	if a11yOS == "windows" || a11yOS == "darwin" {
		if (out.Role == a11y.RoleSlider || out.Role == a11y.RoleSpinButton) && focusable {
			actions = append(actions, a11y.ActionIncrement, a11y.ActionDecrement)
		}
		switch {
		case out.States.Has(a11y.StateExpanded):
			actions = append(actions, a11y.ActionCollapse)
		case out.States.Has(a11y.StateExpandable):
			actions = append(actions, a11y.ActionExpand)
		}
	}
	return actions
}

// a11yOS is the system whose accessibility service the tree is for.
var a11yOS = runtime.GOOS

// readControl takes a native control's state from the page: what a person
// ticked or moved is there, and in the reference document only once the
// program has taken it up.
func (w *Window) readControl(out *a11y.Node, n *dom.Node) {
	if n.Tag() != "input" {
		return
	}
	cs, ok := w.doc.Page().State(w.doc.PageID(n.ID()))
	if !ok {
		return
	}
	switch strings.ToLower(attr(n, "type")) {
	case "checkbox", "radio":
		out.States &^= a11y.StateChecked | a11y.StateMixed
		switch {
		case cs.Indeterminate:
			out.States |= a11y.StateMixed
		case cs.Checked:
			out.States |= a11y.StateChecked
		}
	case "range":
		if v, err := strconv.ParseFloat(cs.Value, 64); err == nil && out.Range != nil {
			out.Range.Value = v
			if _, said := n.Attr("aria-valuetext"); !said {
				out.Value = cs.Value
			}
		}
	}
}
