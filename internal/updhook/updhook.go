// Package updhook lets an app and its development harness drive an in-app
// updater without the app importing the update package, and its network code.
package updhook

// Hook is what the harness reads and drives.
type Hook struct {
	// Report is the updater's state as JSON values.
	Report func() map[string]any
	// Begin starts the step "check", "download" or "apply" in the background.
	Begin func(step string) error
}

// Of returns the hook of an updater, and false for a value that is none. The
// update package sets it; it is nil in a program without that package.
var Of func(updater any) (Hook, bool)
