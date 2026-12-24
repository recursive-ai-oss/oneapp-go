package oneapp

import (
	"strconv"
	"strings"

	"recursiveai.org/go/oneplatform/a11y"
)

// Limits of a table's spans and of the cells placed around them.
const (
	maxSpan      = 1000
	maxGridSlots = 1 << 16
)

// placeTable tells a table, its rows and cells their size and place where the
// structure alone does not: with spans, or with ARIA's row and column numbers
// for a table whose rows are not all there.
func (ax *axTree) placeTable(table a11y.NodeID) {
	s := ax.s
	// number reads a positive integer attribute, 0 when absent or unusable.
	number := func(id a11y.NodeID, names ...string) int {
		m := ax.nodes[id]
		if m == nil || m.el == nil {
			return 0
		}
		for _, name := range names {
			said, ok := m.el.Attr(name)
			if !ok {
				continue
			}
			if v, err := strconv.Atoi(strings.TrimSpace(said)); err == nil && v > 0 {
				return min(v, 1<<30)
			}
		}
		return 0
	}
	var rows []a11y.NodeID
	var walk func(id a11y.NodeID, depth int)
	walk = func(id a11y.NodeID, depth int) {
		for _, c := range s.nodes[id].Children {
			switch s.nodes[c].Role {
			case a11y.RoleRow:
				rows = append(rows, c)
			case a11y.RoleTable:
			default:
				if depth < 64 {
					walk(c, depth+1)
				}
			}
		}
	}
	walk(table, 0)

	unknown := a11y.Table{RowCount: -1, ColumnCount: -1, RowIndex: -1, ColumnIndex: -1, RowSpan: -1, ColumnSpan: -1}
	places := map[a11y.NodeID]a11y.Table{}
	taken := map[[2]int]bool{}
	needed := false
	size := unknown
	if v := number(table, "aria-rowcount"); v > 0 {
		size.RowCount, needed = v, true
	}
	if v := number(table, "aria-colcount"); v > 0 {
		size.ColumnCount, needed = v, true
	}
	at := 0
	for _, row := range rows {
		if v := number(row, "aria-rowindex"); v > 0 {
			at, needed = v-1, true
		}
		place := unknown
		place.RowIndex = at
		places[row] = place
		col := 0
		for _, cell := range s.nodes[row].Children {
			switch s.nodes[cell].Role {
			case a11y.RoleCell, a11y.RoleColumnHeader, a11y.RoleRowHeader:
			default:
				continue
			}
			for taken[[2]int{at, col}] {
				col++
			}
			if v := number(cell, "aria-colindex"); v > 0 {
				col, needed = v-1, true
			}
			across := max(min(number(cell, "colspan", "aria-colspan"), maxSpan), 1)
			down := max(min(number(cell, "rowspan", "aria-rowspan"), maxSpan), 1)
			needed = needed || across > 1 || down > 1
			for r := 1; r < down && len(taken) < maxGridSlots; r++ {
				for c := range across {
					taken[[2]int{at + r, col + c}] = true
				}
			}
			places[cell] = a11y.Table{RowCount: -1, ColumnCount: -1, RowIndex: at, ColumnIndex: col, RowSpan: down, ColumnSpan: across}
			col += across
		}
		at++
	}
	if !needed && !ax.tables[table] {
		return
	}
	if !needed {
		places[table] = unknown
		for id := range places {
			if n := s.nodes[id]; n.Table != nil {
				n.Table = nil
				ax.put(id, n)
			}
		}
		delete(ax.tables, table)
		return
	}
	ax.tables[table] = true
	places[table] = size
	for id, place := range places {
		n := s.nodes[id]
		n.Table = &place
		ax.put(id, n)
	}
}
