package oneapp_test

import (
	"fmt"
	"os"
	"path/filepath"

	"recursiveai.org/go/oneapp"
)

// A helper program listed under "files" in oneapp.json sits beside the app's
// own program. ResourcePath finds it wherever the package put it.
func ExampleResourcePath() {
	os.Setenv(oneapp.ResourceDirEnv, "/opt/recorder-app") // an installed app needs no override
	defer os.Unsetenv(oneapp.ResourceDirEnv)
	p, _ := oneapp.ResourcePath("bin/recorder")
	fmt.Println(filepath.ToSlash(p))
	// Output: /opt/recorder-app/bin/recorder
}
