package host_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/oneapp/host"
)

// A component that runs on no host is told so.
func ExampleOf() {
	host.Of(nil).WriteClipboard("text", func(err error) { fmt.Println(errors.Is(err, errors.ErrUnsupported)) })
	// Output: true
}
