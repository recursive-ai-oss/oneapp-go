package kit

import (
	"slices"

	"recursiveai.org/go/oneui"
)

// The setters a parent template calls for a parameter. Each may be called
// before the list mounts or while it shows.

// SetModel replaces the data.
func (l *VirtualList) SetModel(m *VirtualListModel) {
	if m == l.Model {
		return
	}
	old := l.Model
	l.Model = m
	if !l.IsMounted() {
		return
	}
	if old != nil {
		old.views = slices.DeleteFunc(old.views, func(v *VirtualList) bool { return v == l })
	}
	if m != nil {
		m.views = append(m.views, l)
	}
	l.rebuild()
}

// rebuild drops every built row and builds the view again.
func (l *VirtualList) rebuild() {
	l.Batch(func() {
		for _, r := range l.rows {
			l.drop(r)
		}
		l.rows = nil
		l.render()
	})
}

// SetID sets the element's id.
func (l *VirtualList) SetID(id string) { l.ID = id; l.setAttr(l.box, "id", id) }

// SetLabel sets the accessible name.
func (l *VirtualList) SetLabel(label string) { l.Label = label; l.setAttr(l.box, "aria-label", label) }

func (l *VirtualList) setAttr(n oneui.NodeID, name, value string) {
	if !l.IsMounted() {
		return
	}
	if value == "" {
		l.Context().RemoveAttribute(n, name)
		return
	}
	l.Context().SetAttribute(n, name, value)
}

// SetHeight sets the box's height in CSS pixels.
func (l *VirtualList) SetHeight(h float64) {
	if h == l.Height {
		return
	}
	l.Height = h
	if l.IsMounted() {
		if l.view = h; l.view <= 0 {
			l.view = defaultListHeight
		}
		l.Context().SetStyle(l.box, "height", px(l.view))
		l.Batch(l.render)
	}
}

// SetRowHeight sets each row's height in CSS pixels.
func (l *VirtualList) SetRowHeight(h float64) {
	if h == l.RowHeight {
		return
	}
	l.RowHeight = h
	if l.IsMounted() {
		l.rebuild()
	}
}

// SetOverscan sets the number of rows built beyond each edge.
func (l *VirtualList) SetOverscan(n int) {
	if n != l.Overscan {
		l.Overscan = n
		if l.IsMounted() {
			l.Batch(l.render)
		}
	}
}

// SetBordered draws or removes the border.
func (l *VirtualList) SetBordered(v bool) {
	l.Bordered = v
	if l.IsMounted() {
		l.Context().SetClass(l.box, "bordered", v)
	}
}

// SetModel replaces the data.
func (d *DataTable) SetModel(m *VirtualListModel) {
	d.Model = m
	if d.body != nil {
		d.body.SetModel(m)
	}
}

// SetColumns replaces the columns' contents. Their number, widths and headings
// are those the table mounted with.
func (d *DataTable) SetColumns(columns []DataColumn) {
	if len(columns) == 0 || (d.body != nil && len(columns) != len(d.body.table.columns)) {
		return
	}
	d.Columns = columns
	if d.body != nil {
		d.body.table.columns = columns
		if d.body.IsMounted() {
			d.body.Batch(d.body.render)
		}
	}
}

// SetID sets the grid's id.
func (d *DataTable) SetID(id string) { d.ID = id; d.setAttr("id", id) }

// SetLabel sets the grid's accessible name.
func (d *DataTable) SetLabel(label string) { d.Label = label; d.setAttr("aria-label", label) }

func (d *DataTable) setAttr(name, value string) {
	if !d.IsMounted() {
		return
	}
	if value == "" {
		d.Context().RemoveAttribute(d.grid, name)
		return
	}
	d.Context().SetAttribute(d.grid, name, value)
}

// SetHeight sets the rows' box height in CSS pixels.
func (d *DataTable) SetHeight(h float64) {
	d.Height = h
	if d.body != nil {
		d.body.SetHeight(h)
	}
}

// SetRowHeight sets one row's height in CSS pixels.
func (d *DataTable) SetRowHeight(h float64) {
	d.RowHeight = h
	if d.body != nil && h > 0 {
		d.body.SetRowHeight(h)
	}
}

// SetSortColumn shows the data as sorted by the column with this header.
func (d *DataTable) SetSortColumn(column string) {
	if column != d.SortColumn {
		d.SortColumn = column
		d.remark()
	}
}

// SetDescending sets the direction of the shown sort.
func (d *DataTable) SetDescending(v bool) {
	if v != d.Descending {
		d.Descending = v
		d.remark()
	}
}

func (d *DataTable) remark() {
	if d.IsMounted() {
		d.Batch(d.marks)
	}
}

// SetOnSort sets the function called when a sortable heading is pressed.
func (d *DataTable) SetOnSort(fn func(column string, descending bool)) { d.OnSort = fn }

// SetGrid sets the role the list mounts with.
func (l *VirtualList) SetGrid(v bool) { l.Grid = v }

// SetWidth sets the box's width in CSS pixels.
func (l *VirtualList) SetWidth(w float64) {
	l.Width = w
	if l.IsMounted() && w > 0 {
		l.Context().SetStyle(l.box, "width", px(w))
	}
}

// SetWidth sets the table's width in CSS pixels.
func (d *DataTable) SetWidth(w float64) {
	d.Width = w
	if d.IsMounted() && w > 0 {
		d.Context().SetStyle(d.grid, "width", px(w))
	}
}

// SetPlain sets whether the table mounts without a border.
func (d *DataTable) SetPlain(v bool) { d.Plain = v }
