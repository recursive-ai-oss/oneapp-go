package oneapp

// Updater is an in-app updater: *update.Updater is the one there is. The
// interface keeps the network code out of programs that do not update
// themselves.
type Updater interface {
	// OnRestart sets the function that ends the program after an update.
	OnRestart(quit func())
}

// WithUpdater gives the app its in-app updater: applying an update then quits
// the app, and the harness's update verb reads and drives it. A nil updater, as
// a build without an update address has, is ignored.
func WithUpdater(u Updater) Option {
	return appOption(func(c *config) { c.Updater = u })
}
