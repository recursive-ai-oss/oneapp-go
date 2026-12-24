package kit

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
)

// CommandFilter is a Command's own match; the zero value is the default one.
type CommandFilter struct {
	// Match reports whether a label or keyword matches what is typed.
	Match func(label, search string) bool
}

// Command is a command palette: a search field over a list that is always
// shown. Up and Down move the selection past disabled items, Ctrl+Home and
// Ctrl+End jump to the ends and Enter runs it. Typing filters by substring or
// subsequence of the label and keywords; separators and empty group headings
// hide.
type Command struct {
	oneui.Base
	// ID is the root element's id; the input's is ID with "-input" unless
	// InputID is set.
	ID string `oneui:"param"`
	// InputID is the search field's id.
	InputID string `oneui:"param"`
	// Label is the accessible name of the field and the list.
	Label string `oneui:"param"`
	// Placeholder is shown in the empty field.
	Placeholder string `oneui:"param"`
	// EmptyText is shown when nothing matches; empty means "No results.".
	EmptyText string `oneui:"param"`
	// Items are shown in order. An item's Group names the heading it is under.
	Items []ActionItem `oneui:"param"`
	// Loop makes the arrows wrap at the ends.
	Loop bool `oneui:"param"`
	// Filter replaces the default match of an item's label against the search.
	Filter CommandFilter `oneui:"param"`
	// OnSelect receives the value of the item that was run.
	OnSelect func(string) `oneui:"param"`
	// OnSearchChange receives the search as it is typed.
	OnSearchChange func(string) `oneui:"param"`
	// OnChange receives the value the selection moved to.
	OnChange func(string) `oneui:"param"`

	list  choices
	rows  []*commandRow
	query string
	cur   *choiceRow
}

type commandRow struct {
	Key                        string
	Item                       *choiceRow
	Heading, Shortcut, ID      string
	Separator, IsHeading, Hide bool
}

// IsItem reports whether the row is an item.
func (r *commandRow) IsItem() bool { return r.Item != nil }

// IsSelected is the aria-selected attribute of an item.
func (r *commandRow) IsSelected() string { return boolString(r.Item != nil && r.Item.Cur) }

// Text is an item's label.
func (r *commandRow) Text() string {
	if r.Item == nil {
		return r.Heading
	}
	return r.Item.Label
}

// DisabledAttr is the aria-disabled attribute.
func (r *commandRow) DisabledAttr() string {
	return invalidAttr(r.Item != nil && r.Item.Disabled)
}

func (c *Command) matches(it ActionItem) bool {
	if c.query == "" {
		return true
	}
	match := c.Filter.Match
	if match == nil {
		match = matches
	}
	if match(it.Label, c.query) {
		return true
	}
	for _, k := range it.Keywords {
		if match(k, c.query) {
			return true
		}
	}
	return false
}

// shownRows are the headings, separators and items as shown.
func (c *Command) shownRows() []*commandRow {
	var items []ActionItem
	for _, it := range c.Items {
		if !it.Separator {
			items = append(items, it)
		}
	}
	choice := c.list.sync(items)
	shown := map[string]bool{}
	for i, r := range choice {
		r.Hidden = !c.matches(items[i])
		if !r.Hidden {
			shown[items[i].Group] = true
		}
	}
	if c.cur == nil || c.cur.Hidden || c.cur.Disabled {
		c.cur = c.list.first()
	}
	for _, r := range choice {
		r.Cur = r == c.cur
	}
	c.rows = c.rows[:0]
	group, n := "", 0
	for i, it := range c.Items {
		if it.Separator {
			c.rows = append(c.rows, &commandRow{Key: "s" + strconv.Itoa(i), ID: it.ID, Separator: true, Hide: c.query != ""})
			group = ""
			continue
		}
		if it.Group != "" && it.Group != group {
			c.rows = append(c.rows, &commandRow{Key: "h" + it.Group, Heading: it.Group, IsHeading: true, Hide: !shown[it.Group]})
		}
		group = it.Group
		r := choice[n]
		n++
		id := it.ID
		if id == "" {
			id = c.inputID() + "-" + strconv.Itoa(i)
		}
		c.rows = append(c.rows, &commandRow{Key: "i" + it.Value, Item: r, ID: id, Shortcut: it.Shortcut, Hide: r.Hidden})
	}
	return c.rows
}

func (c *Command) inputID() string {
	switch {
	case c.InputID != "":
		return c.InputID
	case c.ID != "":
		return c.ID + "-input"
	}
	return ""
}

// fieldID is the input's id.
func (c *Command) fieldID() string { return c.inputID() }

// active is the aria-activedescendant attribute.
func (c *Command) active() string {
	for _, r := range c.shownRows() {
		if r.Item != nil && r.Item.Cur && !r.Hide {
			return r.ID
		}
	}
	return ""
}

// noMatch reports whether no item matches the search.
func (c *Command) noMatch() bool {
	for _, r := range c.shownRows() {
		if r.Item != nil && !r.Hide {
			return false
		}
	}
	return true
}

// empty is the text shown when nothing matches.
func (c *Command) empty() string {
	if c.EmptyText == "" {
		return "No results."
	}
	return c.EmptyText
}

func (c *Command) input(e *oneui.Event) {
	c.query, c.cur = e.Value, nil
	c.InvalidateAll()
	if c.OnSearchChange != nil {
		c.OnSearchChange(e.Value)
	}
}

func (c *Command) run(r *choiceRow) {
	if r != nil && !r.Disabled && !r.Hidden && c.OnSelect != nil {
		c.OnSelect(r.Value)
	}
}

func (c *Command) move(to *choiceRow) {
	if to == nil || to == c.cur {
		return
	}
	c.cur = to
	c.InvalidateAll()
	if c.OnChange != nil {
		c.OnChange(to.Value)
	}
}

// step is the next item from the selection in direction d, or nil at an end of
// a list that does not loop.
func (c *Command) step(d int) *choiceRow {
	to := c.list.step(c.cur, d)
	if to == nil || c.Loop {
		return to
	}
	if d > 0 && c.cur == c.list.last() || d < 0 && c.cur == c.list.first() {
		return nil
	}
	return to
}

func (c *Command) key(e *oneui.Event) {
	ctrl := e.Modifiers&changeset.ModControl != 0
	switch {
	case e.Key == "ArrowDown":
		c.move(c.step(1))
	case e.Key == "ArrowUp":
		c.move(c.step(-1))
	case e.Key == "Home" && ctrl:
		c.move(c.list.first())
	case e.Key == "End" && ctrl:
		c.move(c.list.last())
	case e.Key == "Enter":
		c.run(c.cur)
	default:
		return
	}
	e.PreventDefault()
}

// CommandDialog shows a Command in a modal dialog. Running an item does not
// close it; the app hides Model.
type CommandDialog struct {
	oneui.Base
	// Model holds whether the dialog is open.
	Model *Overlay `oneui:"param"`
	// Label names the dialog.
	Label string `oneui:"param"`
	// InputID is the search field's id.
	InputID string `oneui:"param"`
	// Placeholder is shown in the empty field.
	Placeholder string `oneui:"param"`
	// MaxWidth is a CSS width; empty means 384 px.
	MaxWidth string `oneui:"param"`
	// Items are the palette's items.
	Items []ActionItem `oneui:"param"`
	// OnSelect receives the value of the item that was run.
	OnSelect func(string) `oneui:"param"`
	// OnOpenChange hears true when it opens and false when it closes.
	OnOpenChange func(bool) `oneui:"param"`
}

// select passes a run item on.
func (d *CommandDialog) choose(v string) {
	if d.OnSelect != nil {
		d.OnSelect(v)
	}
}

// matches reports whether the letters of q appear in s in order, ignoring
// case; a substring is one such case.
func matches(s, q string) bool {
	rest := []rune(strings.ToLower(q))
	for _, r := range strings.ToLower(s) {
		if len(rest) > 0 && r == rest[0] {
			rest = rest[1:]
		}
	}
	return len(rest) == 0
}

// Combobox is a field that filters a list of options by their labels: Down
// and Up move the highlight, Enter picks, Escape closes (WAI-ARIA Authoring
// Practices, combobox).
type Combobox struct {
	oneui.Base
	// ID is the field's element id.
	ID string `oneui:"param"`
	// Label is the field's accessible name; Placeholder its hint.
	Label       string `oneui:"param"`
	Placeholder string `oneui:"param"`
	// Options are the choices.
	Items []ActionItem `oneui:"param"`
	// Value is the picked option's value.
	Value string `oneui:"param"`
	// OnChange hears a picked value.
	OnChange func(string) `oneui:"param"`
	// Disabled blocks the field.
	Disabled bool `oneui:"param"`
	// EmptyText is shown when nothing matches; empty means "No results.".
	EmptyText string `oneui:"param"`
	// Width is a CSS width; empty means 16 rem.
	Width string `oneui:"param"`
	// OnOpenChange receives whether the list is shown.
	OnOpenChange func(bool) `oneui:"param"`

	// Set by the template, which binds the element; do not set it.
	Field  oneui.ElementRef
	list   choices
	open   bool
	query  string
	cur    *choiceRow
	picked *string
}

// isOpen reports whether the list shows.
func (c *Combobox) isOpen() bool { return c.open }

// expanded is the field's aria-expanded value.
func (c *Combobox) expanded() string { return boolString(c.open) }

func (c *Combobox) value() string {
	// A parent that passes no Value has the field keep what was picked.
	if c.picked != nil && (c.OnChange == nil || c.Value == "") {
		return *c.picked
	}
	return c.Value
}

// shownRows are the options that match what was typed.
func (c *Combobox) rows() []*choiceRow {
	var shown []ActionItem
	for _, o := range c.Items {
		if strings.Contains(strings.ToLower(o.Label), strings.ToLower(c.query)) {
			shown = append(shown, o)
		}
	}
	rows := c.list.sync(shown)
	if c.cur == nil || c.cur.Disabled || !strings.Contains(strings.ToLower(c.cur.Label), strings.ToLower(c.query)) {
		c.cur = c.list.first()
	}
	for _, r := range rows {
		r.Cur, r.On = r == c.cur, r.Value == c.value()
	}
	return rows
}

func (c *Combobox) set(open bool) {
	if open && c.Disabled {
		return
	}
	changed := c.open != open
	c.open = open
	if !open {
		c.query, c.cur = "", nil
		c.restore()
	}
	c.InvalidateAll()
	if changed && c.OnOpenChange != nil {
		c.OnOpenChange(open)
	}
}

// restore shows the label of the chosen value in the field.
func (c *Combobox) restore() {
	if !c.Field.IsBound() {
		return
	}
	label := ""
	for _, o := range c.Items {
		if o.Value == c.value() {
			label = o.Label
		}
	}
	c.Context().SetProperty(c.Field.Node(), "value", label)
}

// OnMounted shows the starting value.
func (c *Combobox) OnMounted() {
	if c.Value != "" {
		c.restore()
	}
}

// noMatch reports whether nothing matches what is typed.
func (c *Combobox) noMatch() bool { return len(c.rows()) == 0 }

// empty is the text shown when nothing matches.
func (c *Combobox) empty() string {
	if c.EmptyText == "" {
		return "No results."
	}
	return c.EmptyText
}

func (c *Combobox) show() {
	if !c.open {
		c.set(true)
	}
}

func (c *Combobox) input(e *oneui.Event) {
	opened := !c.open
	c.query, c.cur, c.open = e.Value, nil, true
	c.InvalidateAll()
	if opened && c.OnOpenChange != nil {
		c.OnOpenChange(true)
	}
}

func (c *Combobox) pick(r *choiceRow) {
	if r == nil || r.Disabled {
		return
	}
	v := r.Value
	c.picked = &v
	label := r.Label
	c.set(false)
	if n := c.Field.Node(); n != 0 {
		c.Context().SetProperty(n, "value", label)
	}
	if c.OnChange != nil {
		c.OnChange(v)
	}
}

func (c *Combobox) key(e *oneui.Event) {
	switch e.Key {
	case "ArrowDown", "ArrowUp":
		if !c.open {
			c.set(true)
			break
		}
		c.cur = c.list.step(c.cur, arrowStep(e.Key))
		c.InvalidateAll()
	case "Enter":
		if !c.open {
			return
		}
		c.pick(c.cur)
	case "Escape":
		if !c.open {
			return
		}
		c.set(false)
	case "Tab":
		c.set(false)
		return
	default:
		return
	}
	e.PreventDefault()
}

func (d *CommandDialog) openChange(open bool) {
	if d.OnOpenChange != nil {
		d.OnOpenChange(open)
	}
}
