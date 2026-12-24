package kit_test

import (
	"fmt"
	"slices"
	"testing"

	"recursiveai.org/go/oneapp/kit"
)

func ExampleDataTable() {
	orders := []int{2, 1, 3}
	m := &kit.VirtualListModel{Len: func() int { return len(orders) }, Selection: kit.SelectOne}
	table := &kit.DataTable{Model: m, Label: "Orders", Columns: []kit.DataColumn{
		{Header: "Order", Sortable: true, Text: func(i int) string { return fmt.Sprintf("#%d", orders[i]) }},
	}, OnSort: func(column string, descending bool) {
		slices.Sort(orders)
		if descending {
			slices.Reverse(orders)
		}
		m.Reset()
	}}
	doc, ctx := mount(table)
	_ = doc.Click("[role=columnheader] button")
	_ = ctx.Commit()
	fmt.Println(text(doc, "[aria-rowindex='2'] [role=gridcell]"))
	_ = doc.Click("[role=columnheader] button")
	_ = ctx.Commit()
	fmt.Println(text(doc, "[aria-rowindex='2'] [role=gridcell]"))
	// Output:
	// #1
	// #3
}

func TestDataTableGrid(t *testing.T) {
	m := &kit.VirtualListModel{Len: func() int { return 5000 }, Selection: kit.SelectOne}
	doc, ctx := mount(&kit.DataTable{Model: m, Columns: []kit.DataColumn{
		{Header: "Order", Sortable: true, Text: func(i int) string { return fmt.Sprintf("#%d", i+1) }},
		{Header: "Total", Align: "right"},
	}})
	grid, _ := doc.Query("[role=grid]")
	if n, _ := grid.Attr("aria-rowcount"); n != "5001" {
		t.Fatalf("aria-rowcount %q", n)
	}
	rows, _ := doc.QueryAll("[role=rowgroup] [role=row]")
	if len(rows) == 0 || len(rows) > 60 {
		t.Fatalf("%d rows built", len(rows))
	}
	_ = doc.Click("[aria-rowindex='3']")
	if err := ctx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := text(doc, "[aria-selected=true] [role=gridcell]"); got != "#2" {
		t.Fatalf("selected %q", got)
	}
}
