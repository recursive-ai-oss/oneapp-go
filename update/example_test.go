package update_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/oneapp/update"
)

func ExampleNew() {
	// A build without an update address has no updater.
	_, err := update.New()
	fmt.Println(errors.Is(err, update.ErrNotConfigured))
	// Output: true
}
