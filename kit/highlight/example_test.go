package highlight_test

import (
	"fmt"

	"recursiveai.org/go/oneapp/kit/highlight"
)

func Example() {
	src := "return 42"
	for _, t := range highlight.Tokenize(src, highlight.Parse("go")) {
		fmt.Printf("%s %q\n", t.Kind, src[t.Start:t.Start+t.Length])
	}
	// Output:
	// Keyword "return"
	// Plain " "
	// Number "42"
}
