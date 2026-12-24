//go:build oneapp_debug && !js

package oneapp

import (
	"testing"

	"recursiveai.org/go/oneui"
)

// A component written in Go alone has no template and leaves reload on.
func TestHasTemplate(t *testing.T) {
	both := map[string]func() oneui.Component{"Page": nil, "written": nil}
	if !hasTemplate(both, map[string]string{"Page.html": ""}) {
		t.Error("a component without a template turned reload off")
	}
	if hasTemplate(both, map[string]string{"Other.html": ""}) {
		t.Error("another folder was taken for the program's")
	}
}
