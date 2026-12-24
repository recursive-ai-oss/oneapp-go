package kit_test

import (
	"fmt"
	"strconv"

	"recursiveai.org/go/oneapp/kit"
)

func ExampleVirtualList() {
	model := &kit.VirtualListModel{
		Len:       func() int { return 100_000 },
		Text:      func(i int) string { return "Row " + strconv.Itoa(i) },
		Selection: kit.SelectOne,
	}
	doc, ctx := mount(&kit.VirtualList{Model: model, Label: "Rows"})
	_ = doc.Click("[aria-posinset='3']")
	_ = ctx.Commit()
	fmt.Println(model.SelectedKeys())
	// Output: [2]
}
