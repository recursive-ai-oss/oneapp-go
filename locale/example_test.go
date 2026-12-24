package locale_test

import (
	"fmt"
	"testing/fstest"

	"recursiveai.org/go/oneapp/locale"
)

func Example() {
	// An app embeds these files.
	files := fstest.MapFS{
		"Strings.json":    {Data: []byte(`{"greeting": "Hello, {name}"}`)},
		"Strings.de.json": {Data: []byte(`{"greeting": "Hallo, {name}"}`)},
	}
	catalog, err := locale.Load(files, "en")
	if err != nil {
		fmt.Println(err)
		return
	}
	s := catalog.For("de-AT")
	fmt.Println(s.Text("greeting", "Ada"), s.Lang(), s.Dir())
	// Output: Hallo, Ada de ltr
}
