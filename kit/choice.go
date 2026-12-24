package kit

import (
	"strconv"

	"recursiveai.org/go/oneui"
)

// ActionItem is one choice of a menu, command palette, combobox or sidebar.
type ActionItem struct {
	// Value is reported when the item is chosen; it also keys the item, so no
	// two items of one list share it.
	Value string
	// Label is the text shown.
	Label string
	// ID is the element's id; empty leaves it off.
	ID string
	// Disabled items are dimmed, skipped by the keys and cannot be chosen.
	Disabled bool
	// Invalid marks a radio as wrong.
	Invalid bool
	// Group is the heading of the Command group the item belongs to.
	Group string
	// Shortcut is the key hint a Command shows at the item's end.
	Shortcut string
	// Keywords are further words a Command's search matches.
	Keywords []string
	// Separator makes the entry a rule between Command items.
	Separator bool
}

// choiceRow is a mounted item: it keeps its element while its value stays.
type choiceRow struct {
	Value, Label, ID string
	Disabled         bool
	Invalid          bool

	Ref    oneui.ElementRef
	On     bool
	Cur    bool
	Hidden bool
}

// TabIndex is the roving tabindex.
func (r *choiceRow) TabIndex() string {
	if r.Cur {
		return "0"
	}
	return "-1"
}

// Pressed is the aria-pressed, aria-checked or aria-selected value of On.
func (r *choiceRow) Pressed() string { return strconv.FormatBool(r.On) }

// Selected is the aria-selected value of the current row.
func (r *choiceRow) Selected() string { return strconv.FormatBool(r.Cur) }

// Current is aria-current=page for the row that is on, else absent.
func (r *choiceRow) Current() string {
	if r.On {
		return "page"
	}
	return ""
}

// DisabledAttr is the aria-disabled attribute: "true" or absent.
func (r *choiceRow) DisabledAttr() string { return invalidAttr(r.Disabled) }

// choices holds the rows of a list of items, stable across renders.
type choices struct {
	rows  []*choiceRow
	byKey map[string]*choiceRow
}

func (c *choices) sync(items []ActionItem) []*choiceRow {
	if c.byKey == nil {
		c.byKey = map[string]*choiceRow{}
	}
	c.rows = c.rows[:0:0]
	for _, it := range items {
		r := c.byKey[it.Value]
		if r == nil {
			r = &choiceRow{}
			c.byKey[it.Value] = r
		}
		r.Value, r.Label, r.ID, r.Disabled, r.Invalid = it.Value, it.Label, it.ID, it.Disabled, it.Invalid
		c.rows = append(c.rows, r)
	}
	return c.rows
}

// step is the next row from at in direction d that is shown and enabled,
// wrapping at the ends; at may be nil (the first or last is taken). It is nil
// when no row can be chosen.
func (c *choices) step(at *choiceRow, d int) *choiceRow {
	n := len(c.rows)
	i := -1
	for j, r := range c.rows {
		if r == at {
			i = j
		}
	}
	if i < 0 && d < 0 {
		i = n
	}
	for range c.rows {
		i = ((i+d)%n + n) % n
		if r := c.rows[i]; !r.Disabled && !r.Hidden {
			return r
		}
	}
	return nil
}

// first is the first row that can be chosen.
func (c *choices) first() *choiceRow { return c.step(nil, 1) }

// last is the last row that can be chosen.
func (c *choices) last() *choiceRow { return c.step(nil, -1) }

// arrowStep maps a key to a direction: -1 for Up and Left, 1 for Down and
// Right, 0 for any other.
func arrowStep(key string) int {
	switch key {
	case "ArrowUp", "ArrowLeft":
		return -1
	case "ArrowDown", "ArrowRight":
		return 1
	}
	return 0
}

// InvalidAttr is the aria-invalid attribute.
func (r *choiceRow) InvalidAttr() string { return invalidAttr(r.Invalid) }
