package update_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/update"
)

func ExampleCompareVersions() {
	fmt.Println(update.CompareVersions("2.0.0-rc.1", "2.0.0"))
	// Output:
	// -1 <nil>
}
