package kit

import (
	"recursiveai.org/go/oneui"
	"recursiveai.org/go/oneui/changeset"
	"strings"
)

// DataColumn is one column of a [DataTable].
type DataColumn struct {
	// Header is the column's heading, and its name in OnSort.
	Header string
	// Key names the column to OnSort and SortColumn; empty means Header.
	Key string
	// Text is the cell of row i. Cell, when set, is used instead.
	Text func(i int) string
	// Cell builds the component shown in row i, disposed when the row leaves
	// the built range.
	Cell func(i int) oneui.Component
	// Width is a CSS grid track ("8rem", "20%", "2fr"); empty means "1fr".
	Width string
	// Align is "left" (the default), "center" or "right".
	Align TextAlign
	// Sortable makes the heading a button that sorts by the column.
	Sortable bool
}

// DataTable is a grid of any number of rows that builds only the ones in
// view, under a heading row. The rows, their selection and the keys that move
// it are those of [VirtualList]. Pressing a sortable heading calls OnSort,
// ascending first and then flipping; the application orders its data and calls
// Model.Reset. Set the fields before the table mounts.
type DataTable struct {
	oneui.Base
	// Model is required. Its Row and Text are not used: the columns draw the cells.
	Model *VirtualListModel `oneui:"param"`
	// Columns is required.
	Columns []DataColumn `oneui:"param"`
	// ID is the grid's id; Label its accessible name.
	ID    string `oneui:"param"`
	Label string `oneui:"param"`
	// Width is the table's width in pixels; zero fills the container.
	Width float64 `oneui:"param"`
	// Plain drops the border.
	Plain bool `oneui:"param"`
	// Height is the rows' box in CSS pixels (default 384); RowHeight one row
	// with its rule (default 37).
	Height    float64 `oneui:"param"`
	RowHeight float64 `oneui:"param"`
	// SortColumn is the Header of the column the data is sorted by, empty for
	// none; Descending is that sort's direction.
	SortColumn string `oneui:"param"`
	Descending bool   `oneui:"param"`
	// OnSort is called when a sortable heading is pressed.
	OnSort func(column string, descending bool) `oneui:"param"`

	grid   changeset.NodeID
	body   *VirtualList
	heads  []changeset.NodeID
	arrows []changeset.NodeID
}

const dataTableCSS = `.data-table{display:flex;flex-direction:column;border:1px solid var(--border);border-radius:var(--radius);overflow:hidden;font-size:14px;line-height:20px;color:var(--foreground)}
.data-table .head,.data-table .virtual-list>.space>.row{display:grid;align-items:center;padding:0;column-gap:0}
.data-table{box-sizing:border-box}
.data-table.plain{border:0}
.data-table .head>.cell{display:flex;align-items:center;align-self:stretch}
.data-table .head>.cell.right{justify-content:flex-end}
.data-table .head>.cell.center{justify-content:center}
.data-table .head{box-sizing:content-box;flex-shrink:0;height:40px;border-bottom:1px solid var(--border);font-weight:500}
.data-table .virtual-list>.space>.row{border-bottom:1px solid var(--border)}
.data-table .virtual-list>.space>.row:hover{background:color-mix(in srgb,var(--muted) 50%,transparent)}
.data-table .virtual-list>.space>.row[aria-selected="true"]{background:var(--muted);color:var(--foreground)}
.data-table .cell{padding:0 8px;overflow:hidden;white-space:nowrap;text-align:left}
.data-table .cell.center{text-align:center}
.data-table .cell.right{text-align:right}
.data-table .sort{border:0;background:transparent;border-radius:var(--radius-md);height:32px;padding:0 8px;margin-left:-8px;font:inherit;color:inherit;cursor:pointer}
.data-table .sort:hover{background:var(--accent)}
.data-table .sort:focus-visible{box-shadow:0 0 0 3px color-mix(in srgb,var(--ring) 50%,transparent)}`

type tableBody struct {
	grid    changeset.NodeID
	columns []DataColumn
	tracks  string
}

type tableCell struct {
	node, text changeset.NodeID
	comp       oneui.Component
	shown      string
}

func cellClass(align string) string {
	if align == "center" || align == "right" {
		return "cell " + align
	}
	return "cell"
}

func (t *tableBody) build(l *VirtualList, r *listRow) {
	c := l.Context()
	c.SetStyle(r.node, "grid-template-columns", t.tracks)
	for _, col := range t.columns {
		cell := &tableCell{node: c.CreateElement("div")}
		c.SetAttribute(cell.node, "class", cellClass(string(col.Align)))
		c.SetAttribute(cell.node, "role", "gridcell")
		if col.Cell == nil {
			cell.text = c.CreateText("")
			c.Insert(cell.node, cell.text, oneui.Append)
		}
		c.Insert(r.node, cell.node, oneui.Append)
		r.cells = append(r.cells, cell)
	}
}

func (t *tableBody) fill(l *VirtualList, r *listRow, i int, fresh bool) {
	c := l.Context()
	for n, col := range t.columns {
		cell := r.cells[n]
		switch {
		case col.Cell != nil:
			if fresh {
				cell.comp = col.Cell(i)
				if err := l.Mount(cell.node, cell.comp, oneui.Append); err != nil {
					c.Report(err)
					cell.comp = nil
				}
			}
		case col.Text != nil:
			if v := col.Text(i); v != cell.shown {
				cell.shown = v
				c.SetText(cell.text, v)
			}
		}
	}
}

// Build creates the heading row and the list of rows under it.
func (d *DataTable) Build(parent, before oneui.NodeID) {
	c := d.Context()
	c.AddStyleSheet("kit-data-table", dataTableCSS)
	grid := c.CreateElement("div")
	class := "data-table"
	if d.Plain {
		class += " plain"
	}
	c.SetAttribute(grid, "class", class)
	if d.Width > 0 {
		c.SetStyle(grid, "width", px(d.Width))
	}
	c.SetAttribute(grid, "role", "grid")
	if d.ID != "" {
		c.SetAttribute(grid, "id", d.ID)
	}
	if d.Label != "" {
		c.SetAttribute(grid, "aria-label", d.Label)
	}
	tracks := ""
	for _, col := range d.Columns {
		w := col.Width
		if w == "" {
			w = "1fr"
		}
		tracks += w + " "
	}
	tracks = strings.TrimSpace(tracks)
	head := c.CreateElement("div")
	c.SetAttribute(head, "class", "head")
	c.SetAttribute(head, "role", "row")
	c.SetAttribute(head, "aria-rowindex", "1")
	c.SetStyle(head, "grid-template-columns", tracks)
	d.heads, d.arrows = make([]changeset.NodeID, len(d.Columns)), make([]changeset.NodeID, len(d.Columns))
	for i, col := range d.Columns {
		h := c.CreateElement("div")
		c.SetAttribute(h, "class", cellClass(string(col.Align)))
		c.SetAttribute(h, "role", "columnheader")
		if col.Sortable {
			b := c.CreateElement("button")
			c.SetAttribute(b, "type", "button")
			c.SetAttribute(b, "class", "sort")
			c.Insert(b, c.CreateText(col.Header+" "), oneui.Append)
			arrow := c.CreateElement("span")
			c.SetAttribute(arrow, "aria-hidden", "true")
			d.arrows[i] = c.CreateText("")
			c.Insert(arrow, d.arrows[i], oneui.Append)
			c.Insert(b, arrow, oneui.Append)
			c.Insert(h, b, oneui.Append)
			c.AddListener(b, "click", func(*changeset.Event) { d.sort(col.key()) })
		} else {
			c.Insert(h, c.CreateText(col.Header), oneui.Append)
		}
		d.heads[i] = h
		c.Insert(head, h, oneui.Append)
	}
	c.Insert(grid, head, oneui.Append)
	c.Insert(parent, grid, before)
	d.grid = grid
	d.Adopt(grid)
	d.marks()
	row := d.RowHeight
	if row <= 0 {
		row = 37
	}
	height := d.Height
	if height > 0 {
		// Height is the whole table's: the heading and the border come out of it.
		height = max(height-41, row)
		if !d.Plain {
			height = max(height-2, row)
		}
	}
	body := &VirtualList{Model: d.Model, Height: height, RowHeight: row,
		table: &tableBody{grid: grid, columns: d.Columns, tracks: tracks}}
	d.body = body
	if err := d.Mount(grid, body, oneui.Append); err != nil {
		c.Report(err)
	}
}

// Update does nothing: the rows follow the model's notifications.
func (d *DataTable) Update(uint64) {}

func (d *DataTable) sort(column string) {
	d.Descending = d.SortColumn == column && !d.Descending
	d.SortColumn = column
	d.Batch(func() {
		d.marks()
		if d.OnSort != nil {
			d.OnSort(column, d.Descending)
		}
	})
}

// marks shows the sort on the headings.
func (d *DataTable) marks() {
	c := d.Context()
	for i, col := range d.Columns {
		if !col.Sortable {
			continue
		}
		sorted, arrow := "none", ""
		if col.key() == d.SortColumn {
			sorted, arrow = "ascending", "\u2191"
			if d.Descending {
				sorted, arrow = "descending", "\u2193"
			}
		}
		c.SetAttribute(d.heads[i], "aria-sort", sorted)
		c.SetText(d.arrows[i], arrow)
	}
}

func (c DataColumn) key() string {
	if c.Key != "" {
		return c.Key
	}
	return c.Header
}
