package browser

import (
	"context"
	"errors"
	"fmt"

	"recursiveai.org/go/oneapp/host"
)

// The device calls of a page: where it is, a photograph and a check that the
// person is the device's owner. A browser asks the person itself and offers
// them in a secure context only (https or localhost). Outside js/wasm every
// call returns an error matching [ErrDeviceUnavailable].

var (
	// ErrDeviceUnavailable means the browser or the page's context lacks the
	// API. It matches errors.ErrUnsupported.
	ErrDeviceUnavailable = fmt.Errorf("browser: the device feature is not available: %w", errors.ErrUnsupported)
	// ErrPermissionDenied means the person or a policy refused access. It is
	// host.ErrPermissionDenied.
	ErrPermissionDenied = host.ErrPermissionDenied
	// ErrPositionTimeout means no position arrived within the timeout. It
	// matches context.DeadlineExceeded.
	ErrPositionTimeout = fmt.Errorf("browser: no position in time: %w", context.DeadlineExceeded)
	// ErrPositionUnavailable means the position could not be determined.
	ErrPositionUnavailable = errors.New("browser: the position is not available")
	// ErrCanceled means the person dismissed or refused the prompt. A browser
	// does not say which of the two happened. It is host.ErrCanceled.
	ErrCanceled = host.ErrCanceled
)
