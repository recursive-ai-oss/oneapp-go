package kit

import (
	"recursiveai.org/go/oneapp/internal/listen"
	"strings"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// SidebarModel is whether one sidebar is expanded. The app creates it with
// NewSidebarModel, shares it between a SidebarPanel and its triggers, may set
// it from code and hears changes with OnChange. It is used on the UI thread.
type SidebarModel struct {
	open     *Overlay
	onChange listen.List[func(bool)]
}

// NewSidebarModel returns a model that starts expanded or collapsed.
func NewSidebarModel(open bool) *SidebarModel {
	m := &SidebarModel{open: NewOverlay()}
	m.open.SetOpen(open)
	return m
}

// Open reports whether the sidebar is expanded.
func (m *SidebarModel) Open() bool { return m != nil && m.open.IsOpen() }

// SetOpen expands or collapses it.
func (m *SidebarModel) SetOpen(v bool) {
	if m == nil || m.open.IsOpen() == v {
		return
	}
	m.open.SetOpen(v)
	for f := range m.onChange.All() {
		f(v)
	}
}

// Toggle flips it.
func (m *SidebarModel) Toggle() { m.SetOpen(!m.Open()) }

// OnChange calls f after the state changes. The returned function removes the
// listener.
func (m *SidebarModel) OnChange(f func(bool)) (remove func()) {
	if m == nil {
		return func() {}
	}
	return m.onChange.Add(f)
}

func (m *SidebarModel) watch(b *oneui.Base) {
	if m != nil {
		b.AtDispose(m.open.OnChange(b.InvalidateAll))
	}
}

// SidebarProvider holds a sidebar and the page beside it, and toggles the
// sidebar on Ctrl or Cmd with the shortcut key.
type SidebarProvider struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Model is the sidebar's state.
	Model *SidebarModel `oneui:"param"`
	// ShortcutKey toggles the sidebar with Ctrl or Cmd; empty means "b".
	ShortcutKey string `oneui:"param"`
	// Width and Height are CSS lengths.
	Width string `oneui:"param"`
	// Height is a CSS length.
	Height string `oneui:"param"`
}

func (p *SidebarProvider) shortcut(e *oneui.Event) {
	key := p.ShortcutKey
	if key == "" {
		key = "b"
	}
	if e.Modifiers&(changeset.ModControl|changeset.ModMeta) == 0 || !strings.EqualFold(e.Key, key) {
		return
	}
	e.PreventDefault()
	p.Model.Toggle()
}

// SidebarPanel is the sidebar itself, built from SidebarHeader, SidebarContent
// and the other Sidebar parts.
type SidebarPanel struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Model is the expanded state.
	Model *SidebarModel `oneui:"param"`
	// Side is "" or "left", or "right".
	Side Side `oneui:"param"`
	// Variant is "" or "sidebar", or "floating".
	Variant SidebarVariant `oneui:"param"`
	// Collapsible is "" or "offcanvas" (collapses to nothing), "icon" (to a
	// strip of icons) or "none".
	Collapsible SidebarCollapse `oneui:"param"`
	// Width is the expanded CSS width; empty means 16 rem.
	Width string `oneui:"param"`
	// WidthIcon is the icon strip's CSS width; empty means 3 rem.
	WidthIcon string `oneui:"param"`
}

// OnMounted follows the model.
func (s *SidebarPanel) OnMounted() { s.Model.watch(&s.Base) }

func (s *SidebarPanel) collapsed() bool {
	return s.Collapsible != "none" && s.Model != nil && !s.Model.Open()
}

// state is the data-state attribute.
func (s *SidebarPanel) state() string {
	if s.collapsed() {
		return "collapsed"
	}
	return "expanded"
}

// classes is the element's class list.
func (s *SidebarPanel) classes() string {
	c := "sidebar"
	if s.Variant == "floating" {
		c += " floating"
	}
	if s.Side == "right" {
		c += " right"
	}
	return c
}

// cssWidth is the sidebar's width.
func (s *SidebarPanel) cssWidth() string {
	w := s.Width
	if w == "" {
		w = "16rem"
	}
	if !s.collapsed() {
		return w
	}
	if s.Collapsible != "icon" {
		return "0px"
	}
	icon := s.WidthIcon
	if icon == "" {
		icon = "3rem"
	}
	if s.Variant == "floating" {
		return "calc(" + icon + " + 32px)"
	}
	return icon
}

func (s *SidebarPanel) toggle() { s.Model.Toggle() }

// SidebarTrigger is the button that toggles a sidebar.
type SidebarTrigger struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Model is the sidebar's state.
	Model *SidebarModel `oneui:"param"`
}

// OnMounted follows the model.
func (t *SidebarTrigger) OnMounted() { t.Model.watch(&t.Base) }

// expanded is the aria-expanded attribute.
func (t *SidebarTrigger) expanded() string { return boolString(t.Model.Open()) }

// press toggles the sidebar.
func (t *SidebarTrigger) press() { t.Model.Toggle() }

// SidebarMenuButton is one entry of a sidebar menu.
type SidebarMenuButton struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Active marks the page shown.
	Active bool `oneui:"param"`
	// Size is "" or "default", "sm" or "lg".
	Size Size `oneui:"param"`
	// Variant is "" or "default", or "outline".
	Variant ToggleVariant `oneui:"param"`
	// OnClick is called when the entry is pressed.
	OnClick func() `oneui:"param"`
}

// classes is the element's class list.
func (b *SidebarMenuButton) classes() string {
	return "button size-" + orDefault(b.Size) + " variant-" + orDefault(b.Variant)
}

// current is the aria-current attribute.
func (b *SidebarMenuButton) current() string {
	if b.Active {
		return "page"
	}
	return ""
}

// press calls OnClick.
func (b *SidebarMenuButton) press() {
	if b.OnClick != nil {
		b.OnClick()
	}
}

// SidebarGroupAction is the button beside a group's label.
type SidebarGroupAction struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// press calls OnClick.
func (a *SidebarGroupAction) press() {
	if a.OnClick != nil {
		a.OnClick()
	}
}

// SidebarMenuAction is the button at the end of a menu entry.
type SidebarMenuAction struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnClick is called when the button is pressed.
	OnClick func() `oneui:"param"`
}

// press calls OnClick.
func (a *SidebarMenuAction) press() {
	if a.OnClick != nil {
		a.OnClick()
	}
}

// SidebarInput is a search or filter field in a sidebar.
type SidebarInput struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Placeholder is shown while the field is empty.
	Placeholder string `oneui:"param"`
	// Label is the accessible name.
	Label string `oneui:"param"`
	// OnChange receives the text as it is typed.
	OnChange func(string) `oneui:"param"`
}

func (i *SidebarInput) typed(e *oneui.Event) {
	if i.OnChange != nil {
		i.OnChange(e.Value)
	}
}

// SidebarHeader is the top of a sidebar.
type SidebarHeader struct{ oneui.Base }

// SidebarContent is its scrolling middle.
type SidebarContent struct{ oneui.Base }

// SidebarFooter is its bottom.
type SidebarFooter struct{ oneui.Base }

// SidebarGroup is a labelled section.
type SidebarGroup struct{ oneui.Base }

// SidebarGroupLabel names a section.
type SidebarGroupLabel struct{ oneui.Base }

// SidebarMenu is a list of entries.
type SidebarMenu struct{ oneui.Base }

// SidebarMenuItem holds an entry with its action and badge.
type SidebarMenuItem struct{ oneui.Base }

// SidebarMenuBadge is a count on an entry.
type SidebarMenuBadge struct{ oneui.Base }

// SidebarMenuSub is an indented list under an entry.
type SidebarMenuSub struct{ oneui.Base }

// SidebarSeparator is a rule between sections.
type SidebarSeparator struct{ oneui.Base }

// SidebarInset is the page beside the sidebar.
type SidebarInset struct{ oneui.Base }
