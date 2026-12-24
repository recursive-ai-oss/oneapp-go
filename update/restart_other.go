//go:build !unix && !windows

package update

func restartAfterExit(string) error { return ErrUnsupported }
