package oneapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"recursiveai.org/go/oneapp/internal/listen"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// FaultSource says where a panic nothing caught came from.
type FaultSource uint8

// The sources.
const (
	// FaultEventHandler is a page event listener. By default the event goes on
	// and the app runs on, as in a browser.
	FaultEventHandler FaultSource = iota
	// FaultUI is other UI goroutine work: a posted function or a timer.
	FaultUI
	// FaultContinuation is the function a Go worker returned.
	FaultContinuation
	// FaultBackground is a Go worker; the process ends.
	FaultBackground
)

var faultSources = [...]string{"EventHandler", "UIThread", "Continuation", "BackgroundThread"}

// String returns the source's name.
func (s FaultSource) String() string { return faultSources[s] }

// Fault is a panic that reached the app.
type Fault struct {
	// Source says where the panic was raised.
	Source FaultSource
	// Value is what was passed to panic, and Stack the goroutine's stack there.
	Value any
	Stack []byte
	// CanContinue reports whether Continue can be honoured.
	CanContinue bool
	// Continue drops the panic: the listener, posted function or continuation
	// is abandoned where it panicked and the app runs on. It starts true for
	// FaultEventHandler and false otherwise; when false, or when CanContinue is,
	// the panic goes on after the report is written.
	Continue bool
	// ReportPath is the crash report written if the panic ends the process,
	// empty when reports are off.
	ReportPath string
}

type faults struct {
	handlers listen.List[func(*Fault)]
}

// OnFault registers fn to hear every panic the app's own goroutines did not
// catch: in page listeners, posted functions, timers and Go workers. Nothing
// is sent anywhere. fn runs where the panic happened, which for
// FaultBackground is the worker's goroutine; register before Run.
// The returned function removes it.
func (a *App) OnFault(fn func(*Fault)) (remove func()) {
	return a.ext.faults.handlers.Add(fn)
}

// WithCrashReports sets the folder for crash reports, by default "crashes" in
// the app's state folder. An empty folder turns reports off.
func WithCrashReports(dir string) Option {
	return appOption(func(c *config) {
		c.integration.crashDir, c.integration.noCrashFiles = dir, dir == ""
	})
}

// CrashReportDir returns the folder crash reports go to, or "" when they are
// off.
func (a *App) CrashReportDir() string {
	in := a.cfg.integration
	switch {
	case in.noCrashFiles:
		return ""
	case in.crashDir != "":
		return in.crashDir
	case a.StateDir() == "":
		return ""
	}
	return filepath.Join(a.StateDir(), "crashes")
}

// Go runs work on a new goroutine and, when it returns a function, runs that
// on the UI goroutine. ctx is [App.Context], canceled when the app ends, after
// which the returned function is not run. A panic in either reaches OnFault and the crash
// report.
func (a *App) Go(work func(ctx context.Context) (then func())) {
	go func() {
		defer a.recovered(FaultBackground)
		if then := work(a.life); then != nil {
			a.Post(func() { a.guard(FaultContinuation, then) })
		}
	}()
}

// guard runs UI goroutine work, reporting a panic.
func (a *App) guard(src FaultSource, fn func()) {
	defer a.recovered(src)
	fn()
}

// recovered must be deferred directly. It reports a panic and lets it go on
// unless a handler chose to continue.
func (a *App) recovered(src FaultSource) {
	if r := recover(); r != nil {
		if !a.fault(src, r) {
			panic(r)
		}
	}
}

// fault offers a panic to the handlers and reports whether the app goes on.
func (a *App) fault(src FaultSource, value any) bool {
	f := &Fault{Source: src, Value: value, Stack: debug.Stack(), CanContinue: src != FaultBackground, Continue: src == FaultEventHandler}
	if dir := a.CrashReportDir(); dir != "" {
		f.ReportPath = filepath.Join(dir, fmt.Sprintf("crash-%s-%d.txt", time.Now().UTC().Format("20060102T150405Z"), os.Getpid()))
	}
	for h := range a.ext.faults.handlers.All() {
		func() {
			// A handler's own panic never becomes a second crash.
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintln(os.Stderr, "oneapp: fault handler panicked:", r)
				}
			}()
			h(f)
		}()
	}
	if f.CanContinue && f.Continue {
		if a.ext.faults.handlers.Len() == 0 {
			fmt.Fprintf(os.Stderr, "oneapp: panic in an event listener: %v\n%s", value, f.Stack)
		}
		return true
	}
	if f.ReportPath != "" {
		if err := a.writeReport(f); err != nil {
			fmt.Fprintln(os.Stderr, "oneapp: crash report:", err)
		}
	}
	return false
}

func (a *App) writeReport(f *Fault) error {
	if err := os.MkdirAll(filepath.Dir(f.ReportPath), 0o700); err != nil {
		return err
	}
	var b strings.Builder
	version := "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		version = bi.Main.Version
	}
	fmt.Fprintf(&b, "Time: %s\nApp: %s (%s)\nVersion: %s\nSource: %s\nSystem: %s/%s\nRuntime: %s\n\nPanic: %v\n\n%s",
		time.Now().UTC().Format(time.RFC3339), a.cfg.ID, a.cfg.Title, version, f.Source, runtime.GOOS, runtime.GOARCH, runtime.Version(), f.Value, f.Stack)
	out, err := os.OpenFile(f.ReportPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = out.WriteString(b.String())
	return errors.Join(err, out.Close())
}
