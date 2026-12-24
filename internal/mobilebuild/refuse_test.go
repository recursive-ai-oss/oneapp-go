//go:build !oneapp_checkgo

package mobilebuild

import (
	"context"
	"strings"
	"testing"
)

// Build asks the go command before it builds anything.
func TestBuildRefusesUntestedGo(t *testing.T) {
	saved := testedGo
	defer func() { testedGo = saved }()
	testedGo = []string{"1.0"}
	for _, target := range []string{Android, IOSSimulator} {
		_, err := Build(context.Background(), Options{Target: target, Dir: "testdata/app", Output: t.TempDir(), ID: "org.example.app"})
		if err == nil || !strings.Contains(err.Error(), "tested with Go 1.0.x only") {
			t.Errorf("%s: %v", target, err)
		}
	}
}
