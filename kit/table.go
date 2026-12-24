package kit

import (
	"strconv"

	"recursiveai.org/go/oneui"
)

// Table is a data table inside a horizontally scrolling container. Its parts
// are TableCaption, TableHeader, TableBody and TableFooter, with TableRow,
// TableHead and TableCell inside them.
type Table struct {
	oneui.Base
	// ID is the table element's id.
	ID string `oneui:"param"`
	// Label is the table's accessible name.
	Label string `oneui:"param"`
}

// TableHeader is the thead part.
type TableHeader struct{ oneui.Base }

// TableBody is the tbody part.
type TableBody struct{ oneui.Base }

// TableFooter is the tfoot part: a muted band with a top border.
type TableFooter struct{ oneui.Base }

// TableCaption is the caption, shown below the table.
type TableCaption struct{ oneui.Base }

// TableRow is a row. A selected row has aria-selected=true and data-state=selected.
type TableRow struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Selected marks the row as selected.
	Selected bool `oneui:"param"`
}

// state is the data-state attribute.
func (r *TableRow) state() string {
	if r.Selected {
		return "selected"
	}
	return ""
}

// ariaSelected is the aria-selected attribute: "true" or absent.
func (r *TableRow) ariaSelected() string { return invalidAttr(r.Selected) }

// TableHead is a header cell (th).
type TableHead struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Scope is "col" (the default) or "row".
	Scope string `oneui:"param"`
	// Width is a CSS width such as "120px"; empty leaves it to the table.
	Width string `oneui:"param"`
	// Align is "" (start), "center" or "right".
	Align TextAlign `oneui:"param"`
	// ColSpan is the number of columns the cell spans; 0 or 1 is one.
	ColSpan int `oneui:"param"`
}

// scopeAttr is the scope attribute.
func (h *TableHead) scopeAttr() string {
	if h.Scope == "" {
		return "col"
	}
	return h.Scope
}

// colSpanAttr is the colspan attribute; absent for one column.
func (h *TableHead) colSpanAttr() string { return colSpan(h.ColSpan) }

// classes is the element's class list.
func (h *TableHead) classes() string { return "cell " + string(h.Align) }

// TableCell is a data cell (td).
type TableCell struct {
	oneui.Base
	// ID is the element's id.
	ID string `oneui:"param"`
	// Align is "" (start), "center" or "right".
	Align TextAlign `oneui:"param"`
	// ColSpan is the number of columns the cell spans; 0 or 1 is one.
	ColSpan int `oneui:"param"`
	// Medium draws the cell in the medium font weight (a row's name column).
	Medium bool `oneui:"param"`
}

// colSpanAttr is the colspan attribute; absent for one column.
func (c *TableCell) colSpanAttr() string { return colSpan(c.ColSpan) }

// classes is the element's class list.
func (c *TableCell) classes() string {
	s := "cell " + c.Align
	if c.Medium {
		s += " medium"
	}
	return string(s)
}

func colSpan(n int) string {
	if n <= 1 {
		return ""
	}
	return strconv.Itoa(n)
}
