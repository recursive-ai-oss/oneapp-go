package pack

import "runtime"

// hostArch is this machine's GOARCH when it is one a package can target.
func hostArch() string {
	if runtime.GOARCH == "arm64" {
		return "arm64"
	}
	return "amd64"
}
