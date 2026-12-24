//go:build !windows

package update

import "recursiveai.org/go/oneapp/internal/manifest"

func installFolder(string, string, string, string, *manifest.File) error { return ErrUnsupported }

func installPackage(string, string, *manifest.File) error { return ErrUnsupported }
