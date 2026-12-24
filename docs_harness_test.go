package oneapp

import (
	"os"
	"strings"
	"testing"
)

// Every verb of the development listener is listed on the harness page.
func TestHarnessPageListsEveryVerb(t *testing.T) {
	page, err := os.ReadFile("docs/harness.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range allVerbs() {
		if !strings.Contains(string(page), "| `"+v.name+"` |") {
			t.Errorf("docs/harness.md has no row for the verb %q", v.name)
		}
	}
}
