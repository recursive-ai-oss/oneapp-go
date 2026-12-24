package oneapp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"recursiveai.org/go/oneapp/host"
	"recursiveai.org/go/oneplatform/location"
	"recursiveai.org/go/oneplatform/presence"
	"recursiveai.org/go/oneplatform/share"
)

// DeviceError says the machine, or an app on stand-ins, has no such device or
// service. It matches errors.ErrUnsupported.
type DeviceError struct {
	Service string // "camera", "location", "user presence"
	Err     error  // why, or nil
}

// Error names the service and, when known, why it is missing.
func (e *DeviceError) Error() string {
	s := "oneapp: " + e.Service + " is not available"
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Unwrap returns the cause.
func (e *DeviceError) Unwrap() error { return e.Err }

// Is reports whether target is errors.ErrUnsupported.
func (e *DeviceError) Is(target error) bool { return target == errors.ErrUnsupported }

// ValidateShare reports whether r can be shared: it holds text, a web address
// (http or https) or at most share.MaxFiles files. The error matches
// share.ErrInvalid.
func ValidateShare(r share.Request) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.URL != "" {
		if u, err := url.Parse(r.URL); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("%w: %q is not an http or https address", share.ErrInvalid, r.URL)
		}
	}
	return nil
}

// Share offers text, an address or files to the system's share sheet. done,
// which may be nil, runs on the UI goroutine with what became of a sheet that
// was shown; its error is one of [ValidateShare] for a request that cannot be
// shared, or a *share.UnavailableError (matching share.ErrUnavailable) where
// nothing can share it. The status means nothing with an error.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Share(r share.Request, done func(share.Status, error)) {
	r.Files = slices.Clone(r.Files)
	invalid := ValidateShare(r)
	later(a, invalid != nil || a.simulatedServices(), func(ctx context.Context) (share.Status, error) {
		switch {
		case invalid != nil:
			return 0, invalid
		case a.simulatedServices():
			return 0, &share.UnavailableError{Reason: "an app on stand-ins shares nothing"}
		}
		return share.Share(ctx, r)
	}, done)
}

// Locate asks the system's location service where the machine is, once, and
// tells done. A fix measured longer than maxAge before the call is passed over,
// and the wait ends after o.Timeout (zero is location.DefaultTimeout). A
// negative one, or a negative maxAge, is ErrOutOfRange. The errors are otherwise a [*DeviceError] where
// there is no service, location.ErrPermissionDenied (which also matches
// host.ErrPermissionDenied) and context.DeadlineExceeded.
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) Locate(o location.Options, maxAge time.Duration, done func(location.Position, error)) {
	later(a, a.simulatedServices(), func(ctx context.Context) (location.Position, error) {
		p, err := a.locate(ctx, o, maxAge)
		return p, locationError(err)
	}, done)
}

func locationError(err error) error {
	if errors.Is(err, location.ErrPermissionDenied) {
		return fmt.Errorf("%w: %w", host.ErrPermissionDenied, err)
	}
	return err
}

func (a *App) locate(ctx context.Context, o location.Options, maxAge time.Duration) (location.Position, error) {
	if o.Timeout < 0 || maxAge < 0 {
		return location.Position{}, fmt.Errorf("%w: a timeout of %v, a maximum age of %v", ErrOutOfRange, o.Timeout, maxAge)
	}
	if o.Timeout == 0 {
		o.Timeout = location.DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	type fix struct {
		p   location.Position
		err error
	}
	got := make(chan fix, 1)
	// A service stamps a fix when it takes it, a moment before we asked.
	oldest := time.Now().Add(-maxAge - 5*time.Second)
	stop, err := a.watch(ctx, o, func(p location.Position, err error) {
		if err == nil && p.Time.Before(oldest) {
			return
		}
		select {
		case got <- fix{p, err}:
		default:
		}
	})
	if err != nil {
		return location.Position{}, err
	}
	defer stop()
	select {
	case f := <-got:
		return f.p, f.err
	case <-ctx.Done():
		return location.Position{}, ctx.Err()
	}
}

// WatchLocation calls fn on the UI goroutine with every fix, and with what goes
// wrong while watching, until stop is called or the app ends. started is told
// whether the watch began; when it is nil a watch that cannot begin tells fn.
// Call stop on any goroutine.
//
// Start it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); neither fn nor started is called once the app has ended.
func (a *App) WatchLocation(o location.Options, fn func(location.Position, error), started func(error)) (stop func()) {
	ctx, cancel := context.WithCancel(a.life)
	if started == nil && fn != nil {
		started = func(err error) {
			if err != nil && ctx.Err() == nil {
				fn(location.Position{}, err)
			}
		}
	}
	deliver := func(p location.Position, err error) {
		a.Post(func() {
			if ctx.Err() == nil && fn != nil {
				a.guard(FaultContinuation, func() { fn(p, locationError(err)) })
			}
		})
	}
	laterErr(a, a.simulatedServices(), func(context.Context) error {
		close, err := a.watch(ctx, o, deliver)
		if err != nil {
			return locationError(err)
		}
		go func() {
			<-ctx.Done()
			_ = close()
		}()
		return nil
	}, started)
	return cancel
}

// watch starts a watch whose fn runs on the service's goroutine.
func (a *App) watch(ctx context.Context, o location.Options, fn func(location.Position, error)) (stop func() error, err error) {
	if a.simulatedServices() {
		return nil, &DeviceError{Service: "location"}
	}
	if o.DesktopID == "" {
		o.DesktopID = a.cfg.ID
	}
	w, err := location.Watch(ctx, o, fn)
	if errors.Is(err, location.ErrUnavailable) {
		return nil, &DeviceError{Service: "location", Err: err}
	}
	if err != nil {
		return nil, err
	}
	return w.Close, nil
}

// Errors of [App.ConfirmPresence] beyond those of package host.
var (
	// ErrPresenceNotEnrolled means no finger is enrolled and no password is set.
	// It matches errors.ErrUnsupported.
	ErrPresenceNotEnrolled = fmt.Errorf("oneapp: nothing is enrolled to verify the person with: %w", errors.ErrUnsupported)
	// ErrPresenceLockedOut means too many failed attempts locked the sensor. It
	// matches host.ErrNotVerified.
	ErrPresenceLockedOut = fmt.Errorf("oneapp: too many failed attempts: %w", host.ErrNotVerified)
)

// presenceOptions accepts Touch ID or the account password.
var presenceOptions = presence.Options{DeviceCredential: true}

// CanConfirmPresence reports whether [App.ConfirmPresence] can ask. It shows
// nothing.
func (a *App) CanConfirmPresence() bool {
	if a.simulatedServices() {
		return false
	}
	r, err := presence.Can(context.Background(), presenceOptions)
	return err == nil && r == presence.Available
}

// ConfirmPresence asks the person to prove it is them: on macOS with Touch ID
// or the password. A nil error means they did; otherwise it matches
// host.ErrCanceled, host.ErrNotVerified or errors.ErrUnsupported, which is what
// Linux, Windows and an app on stand-ins answer (a [*DeviceError]). reason is
// shown in the prompt and must not be empty (presence.ErrNoReason).
//
// Call it on the UI goroutine (the example of [App.OpenURL] shows how from
// another); done is not called if the app ends before the answer comes.
func (a *App) ConfirmPresence(reason string, done func(error)) {
	laterErr(a, a.simulatedServices(), func(ctx context.Context) error {
		if a.simulatedServices() {
			return &DeviceError{Service: "user presence"}
		}
		r, err := presence.Confirm(ctx, reason, presenceOptions)
		if err != nil {
			return err
		}
		return presenceError(r)
	}, done)
}

func presenceError(r presence.Result) error {
	switch r {
	case presence.Confirmed:
		return nil
	case presence.Failed:
		return host.ErrNotVerified
	case presence.Canceled:
		return host.ErrCanceled
	case presence.NotEnrolled:
		return ErrPresenceNotEnrolled
	case presence.LockedOut:
		return ErrPresenceLockedOut
	}
	return &DeviceError{Service: "user presence"}
}
