package pack

import "runtime"

// ExeName is name as an executable file on this system: `go build -o` writes
// exactly the name it is given, and Windows starts only files with the
// extension.
func ExeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
