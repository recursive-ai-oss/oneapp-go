package kit

import (
	"strconv"
	"time"

	"recursiveai.org/go/oneui"
)

// Collapsible shows and hides content under a button. Put the button's content
// in the trigger slot. With OnOpenChange set it is controlled: it shows only
// Open.
type Collapsible struct {
	oneui.Base
	// TriggerID is the button's id.
	TriggerID string `oneui:"param"`
	// ContentID is the content's id; empty makes one from TriggerID.
	ContentID string `oneui:"param"`
	// Open is the state shown (and, uncontrolled, the starting state).
	Open bool `oneui:"param"`
	// Disabled blocks the button.
	Disabled bool `oneui:"param"`
	// OnOpenChange receives the requested state.
	OnOpenChange func(bool) `oneui:"param"`

	own *bool
}

// isOpen reports whether the content is shown.
func (c *Collapsible) isOpen() bool {
	if c.own != nil && c.OnOpenChange == nil {
		return *c.own
	}
	return c.Open
}

// expanded is the aria-expanded attribute.
func (c *Collapsible) expanded() string { return boolString(c.isOpen()) }

// state is the data-state attribute.
func (c *Collapsible) state() string {
	if c.isOpen() {
		return "open"
	}
	return "closed"
}

// controls is the content's id.
func (c *Collapsible) controls() string {
	if c.ContentID != "" {
		return c.ContentID
	}
	if c.TriggerID != "" {
		return c.TriggerID + "-content"
	}
	return "collapsible-content"
}

// toggle requests the opposite state.
func (c *Collapsible) toggle() {
	if c.Disabled {
		return
	}
	want := !c.isOpen()
	if c.OnOpenChange != nil {
		c.OnOpenChange(want)
	} else {
		c.own = &want
	}
	c.InvalidateAll()
}

// NavigationLink is a link in a NavigationMenu panel.
type NavigationLink struct {
	// ID is the link's element id.
	ID string
	// Href is the address; Value is what OnSelect receives.
	Href, Value string
	// Title and Description are the link's text.
	Title, Description string
	// Active marks the link to the page shown.
	Active bool
}

// NavigationItem is one entry of a NavigationMenu: a link when Href is set,
// else a button that opens a panel of Links.
type NavigationItem struct {
	// Value names the entry.
	Value string
	// Label is the text on the row.
	Label string
	// Href makes the entry a link.
	Href string
	// Active marks the link to the page shown.
	Active bool
	// Disabled blocks the entry.
	Disabled bool
	// Width is the panel's CSS width; empty means 24 rem.
	Width string
	// Links are the panel's links.
	Links []NavigationLink
}

type navLink struct {
	ID, Href, Value, Title, Description string
	Active                              bool

	Ref oneui.ElementRef
}

// current is the aria-current attribute.
func (l *navLink) Current() string {
	if l.Active {
		return "page"
	}
	return ""
}

type navRow struct {
	Value, Label, Href, Width string
	Active, Disabled, Open    bool
	Links                     []NavigationLink

	Ref     oneui.ElementRef
	entries []*navLink
}

// IsLink reports whether the entry is a plain link.
func (r *navRow) IsLink() bool { return r.Href != "" }

// current is the aria-current attribute.
func (r *navRow) Current() string {
	if r.Active {
		return "page"
	}
	return ""
}

// expanded is the aria-expanded attribute.
func (r *navRow) Expanded() string { return boolString(r.Open) }

// PanelID is the panel's id.
func (r *navRow) PanelID() string { return "nav-" + r.Value }

// Choice is the entry's own link.
func (r *navRow) Choice() *navLink { return &navLink{Href: r.Href, Value: r.Value} }

// Entries are the panel's links.
func (r *navRow) Entries() []*navLink {
	for len(r.entries) < len(r.Links) {
		r.entries = append(r.entries, &navLink{})
	}
	r.entries = r.entries[:len(r.Links)]
	for i, l := range r.Links {
		e := r.entries[i]
		e.ID, e.Href, e.Value, e.Title, e.Description, e.Active = l.ID, l.Href, l.Value, l.Title, l.Description, l.Active
	}
	return r.entries
}

// NavigationMenu is a row of links and of buttons that open panels of links.
// Enter, Space or Down opens a panel on its first link, Escape returns to the
// button and Left and Right move along the row. A panel also opens after the
// pointer rests on its button and closes after it leaves.
type NavigationMenu struct {
	oneui.Base
	// Label is the accessible name of the nav landmark.
	Label string `oneui:"param"`
	// Items are the entries in order.
	Items []NavigationItem `oneui:"param"`
	// OnChange receives the open entry's value, or "" when none is open.
	OnChange func(string) `oneui:"param"`
	// OnSelect receives the value of a followed link.
	OnSelect func(string) `oneui:"param"`

	rows  []*navRow
	open  string
	timer *oneui.Timer
}

// shownRows are the entries as shown.
func (n *NavigationMenu) shownRows() []*navRow {
	for len(n.rows) < len(n.Items) {
		n.rows = append(n.rows, &navRow{})
	}
	n.rows = n.rows[:len(n.Items)]
	for i, it := range n.Items {
		r := n.rows[i]
		r.Value, r.Label, r.Href, r.Width = it.Value, it.Label, it.Href, it.Width
		r.Active, r.Disabled, r.Links = it.Active, it.Disabled, it.Links
		n.rows[i].Open = n.open != "" && it.Value == n.open
	}
	return n.rows
}

func (n *NavigationMenu) stop() {
	if n.timer != nil {
		n.timer.Stop()
		n.timer = nil
	}
}

func (n *NavigationMenu) show(value string) {
	n.stop()
	if n.open == value {
		return
	}
	n.open = value
	n.InvalidateAll()
	if n.OnChange != nil {
		n.OnChange(value)
	}
}

func (n *NavigationMenu) later(d time.Duration, value string) {
	n.stop()
	t, err := n.SetTimeout(d, func() { n.timer = nil; n.show(value) })
	if err != nil {
		n.show(value)
		return
	}
	n.timer = t
}

func (n *NavigationMenu) enter(r *navRow) {
	n.stop()
	if !r.Disabled && !r.IsLink() && n.open != r.Value {
		n.later(200*time.Millisecond, r.Value)
	}
}

func (n *NavigationMenu) leave(r *navRow) {
	n.stop()
	if n.open == r.Value {
		n.later(150*time.Millisecond, "")
	}
}

func (n *NavigationMenu) toggle(r *navRow) {
	if r.Open {
		n.show("")
		return
	}
	n.show(r.Value)
}

func (n *NavigationMenu) focusFirst(r *navRow) {
	n.Context().AfterCommit(func() {
		if e := r.Entries(); r.Open && len(e) > 0 {
			_ = e[0].Ref.Focus()
		}
	})
}

func (n *NavigationMenu) key(r *navRow, e *oneui.Event) {
	switch e.Key {
	case "ArrowDown", "Enter", " ":
		if r.IsLink() {
			return
		}
		n.show(r.Value)
		n.focusFirst(r)
	case "Escape":
		n.show("")
	case "ArrowLeft", "ArrowRight":
		d := arrowStep(e.Key)
		for i, x := range n.rows {
			if x == r {
				_ = n.rows[(i+d+len(n.rows))%len(n.rows)].Ref.Focus()
			}
		}
	default:
		return
	}
	e.PreventDefault()
}

func (n *NavigationMenu) panelKey(r *navRow, e *oneui.Event) {
	if e.Key != "Escape" {
		return
	}
	e.PreventDefault()
	_ = r.Ref.Focus()
	n.show("")
}

func (n *NavigationMenu) follow(l *navLink, e *oneui.Event) {
	n.show("")
	if n.OnSelect != nil {
		n.OnSelect(l.Value)
	}
}

// HoverCard is a card that appears while the pointer rests on its trigger or
// the trigger has the keyboard focus. Put the trigger in the trigger slot.
type HoverCard struct {
	oneui.Base
	// ID is the card's id.
	ID string `oneui:"param"`
	// Width is a CSS width; empty means 16 rem.
	Width string `oneui:"param"`
	// Open keeps the card shown.
	Open bool `oneui:"param"`
	// OpenDelayMs is how long the pointer must rest; zero means 700 ms.
	OpenDelayMs int `oneui:"param"`
	// CloseDelayMs is how long after the pointer leaves; zero means 300 ms.
	CloseDelayMs int `oneui:"param"`

	up    bool
	timer *oneui.Timer
}

// shown reports whether the card is on screen.
func (h *HoverCard) isShown() bool { return h.Open || h.up }

func (h *HoverCard) stop() {
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
}

func (h *HoverCard) set(up bool) {
	h.stop()
	if h.up == up {
		return
	}
	h.up = up
	h.InvalidateAll()
}

func (h *HoverCard) later(ms int, def time.Duration, up bool) {
	h.stop()
	d := time.Duration(ms) * time.Millisecond
	if d <= 0 {
		d = def
	}
	t, err := h.SetTimeout(d, func() { h.timer = nil; h.set(up) })
	if err != nil {
		h.set(up)
		return
	}
	h.timer = t
}

// enter starts the delay before the card appears.
func (h *HoverCard) enter() {
	h.stop()
	if !h.up {
		h.later(h.OpenDelayMs, 700*time.Millisecond, true)
	}
}

// leave starts the delay before the card goes.
func (h *HoverCard) leave() { h.later(h.CloseDelayMs, 300*time.Millisecond, false) }

// focused shows the card at once.
func (h *HoverCard) focused() { h.set(true) }

// key hides the card on Escape.
func (h *HoverCard) key(e *oneui.Event) {
	if e.Key == "Escape" {
		h.set(false)
	}
}

// Sheet is a modal dialog attached to a window edge. The app opens and closes
// Model.
type Sheet struct {
	oneui.Base
	// ID is the panel's id; SheetTitle's SheetID names the sheet.
	ID string `oneui:"param"`
	// Model holds whether the sheet is open.
	Model *Overlay `oneui:"param"`
	// Side is "" or "right", "left", "top" or "bottom".
	Side Side `oneui:"param"`
	// MaxWidth bounds a left or right sheet; empty means 24 rem.
	MaxWidth string `oneui:"param"`
	// HideClose removes the close button.
	HideClose bool `oneui:"param"`
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

func (s *Sheet) openChange(open bool) {
	if s.OnOpenChange != nil {
		s.OnOpenChange(open)
	}
}

// sideName is the edge the sheet is on.
func (s *Sheet) sideName() Side {
	switch s.Side {
	case "left", "top", "bottom":
		return s.Side
	}
	return "right"
}

// titleID is the id of the sheet's title.
func (s *Sheet) titleID() string {
	if s.ID == "" {
		return ""
	}
	return s.ID + "-title"
}

// Drawer is a sheet that floats off the window's edges with rounded corners,
// by default at the bottom with a grab handle and no close button.
type Drawer struct {
	oneui.Base
	// ID is the panel's id.
	ID string `oneui:"param"`
	// Model holds whether the drawer is open.
	Model *Overlay `oneui:"param"`
	// Side is "" or "bottom", "top", "left" or "right".
	Side Side `oneui:"param"`
	// MaxWidth bounds a left or right drawer; empty means 24 rem.
	MaxWidth string `oneui:"param"`
	// ShowClose adds the close button.
	ShowClose bool `oneui:"param"`
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

// sideName is the edge the drawer is on.
func (d *Drawer) sideName() Side {
	switch d.Side {
	case "left", "top", "right":
		return d.Side
	}
	return "bottom"
}

// titleID is the id of the drawer's title.
func (d *Drawer) titleID() string {
	if d.ID == "" {
		return ""
	}
	return d.ID + "-title"
}

// SheetHeader holds a sheet's title and description.
type SheetHeader struct{ oneui.Base }

// SheetFooter is at the end of a sheet's panel.
type SheetFooter struct{ oneui.Base }

// SheetTitle names a sheet; give it the id "<sheet id>-title".
type SheetTitle struct{ oneui.Base }

// SheetDescription is a sheet's secondary text.
type SheetDescription struct{ oneui.Base }

// Pagination is the nav element of a pager built from parts.
type Pagination struct {
	oneui.Base
	// Label names it; empty means "pagination".
	Label string `oneui:"param"`
}

// PaginationContent is the pager's list.
type PaginationContent struct{ oneui.Base }

// PaginationItem is one entry of the list.
type PaginationItem struct{ oneui.Base }

// PaginationLink is a page, previous or next button.
type PaginationLink struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Active marks the current page.
	Active bool `oneui:"param"`
	// Disabled blocks the button.
	Disabled bool `oneui:"param"`
	// Kind is "" or "page", "previous" or "next".
	Kind PaginationKind `oneui:"param"`
	// Label is the accessible name; previous and next have one by default.
	Label string `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// classes is the element's class list.
func (l *PaginationLink) classes() string {
	c := "link "
	switch l.Kind {
	case "previous", "next":
		c += string(l.Kind)
	default:
		c += "page"
	}
	if l.Active {
		c += " active"
	}
	return c
}

// current is the aria-current attribute.
func (l *PaginationLink) current() string {
	if l.Active {
		return "page"
	}
	return ""
}

// name is the aria-label attribute.
func (l *PaginationLink) name() string {
	switch {
	case l.Label != "":
		return l.Label
	case l.Kind == "previous":
		return "Go to previous page"
	case l.Kind == "next":
		return "Go to next page"
	}
	return ""
}

// isPrevious reports whether this is the previous button.
func (l *PaginationLink) isPrevious() bool { return l.Kind == "previous" }

// isNext reports whether this is the next button.
func (l *PaginationLink) isNext() bool { return l.Kind == "next" }

// press calls OnClick.
func (l *PaginationLink) press() {
	if !l.Disabled && l.OnClick != nil {
		l.OnClick()
	}
}

// PaginationEllipsis stands for pages left out.
type PaginationEllipsis struct{ oneui.Base }

// BreadcrumbItem is one entry of a Breadcrumb built from parts.
type BreadcrumbItem struct{ oneui.Base }

// BreadcrumbLink is a level that can be followed.
type BreadcrumbLink struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Href is the address.
	Href string `oneui:"param"`
}

// BreadcrumbPage is the level shown: aria-current=page.
type BreadcrumbPage struct{ oneui.Base }

// BreadcrumbSeparator is the mark between entries.
type BreadcrumbSeparator struct{ oneui.Base }

// BreadcrumbEllipsis stands for levels left out.
type BreadcrumbEllipsis struct {
	oneui.Base
	// Label is what assistive technology reads; empty means "More".
	Label string `oneui:"param"`
}

// text is the hidden label.
func (b *BreadcrumbEllipsis) text() string {
	if b.Label == "" {
		return "More"
	}
	return b.Label
}

// AlertTitle is an alert's title.
type AlertTitle struct{ oneui.Base }

// AlertDescription is an alert's text.
type AlertDescription struct{ oneui.Base }

// pageItem is an entry of a PaginationBar: a page, or a gap when N is 0.
func pageItems(page, count, siblings int) []pageRow {
	var out []pageRow
	add := func(n int) { out = append(out, pageRow{N: n, On: n == page, Key: strconv.Itoa(n)}) }
	gap := func(k string) { out = append(out, pageRow{Key: k}) }
	// The number of entries is the same wherever the page is: the ends, the
	// page with its siblings and two gaps.
	slots := 2*siblings + 5
	if count <= slots {
		for n := 1; n <= count; n++ {
			add(n)
		}
		return out
	}
	lo, hi := page-siblings, page+siblings
	switch {
	case page <= siblings+3:
		for n := 1; n <= slots-2; n++ {
			add(n)
		}
		gap("b")
		add(count)
	case page >= count-siblings-2:
		add(1)
		gap("a")
		for n := count - slots + 3; n <= count; n++ {
			add(n)
		}
	default:
		add(1)
		gap("a")
		for n := lo; n <= hi; n++ {
			add(n)
		}
		gap("b")
		add(count)
	}
	return out
}

func (d *Drawer) openChange(open bool) {
	if d.OnOpenChange != nil {
		d.OnOpenChange(open)
	}
}
