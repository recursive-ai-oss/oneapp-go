// Package update lets a program update itself: it reads a small signed
// manifest, downloads the newer version, checks it, replaces the installed file
// and restarts.
//
// The developer publishes the packages and one update.json on any web server
// (`oneapp package --update-manifest` writes and signs it). The build writes the
// version, the application id, the manifest's address and the public key into
// the program, so an app needs no configuration:
//
//	u, err := update.New()
//	if err != nil && !errors.Is(err, update.ErrNotConfigured) { ... }
//	oneapp.Run(oneapp.WithUpdater(u), ...)
//
// Nothing is installed that is not named, with its size and SHA-256, by a
// manifest signed with the key built into the program, and an older version is
// refused unless AllowDowngrade is given.
//
// Applying is implemented for a Linux AppImage, a macOS application bundle
// (published with `oneapp package --format zip` on a Mac), a Windows per-user
// installation (`oneapp install --unpackaged`; published with `oneapp package
// --format zip --rid win-x64`) and a Windows MSIX package. Other installations report the
// newer version and refuse to apply it, with ErrManagedElsewhere when a
// package manager owns the files and ErrUnsupported otherwise.
//
// This package is one that talks to the network and starts processes (the
// restart, on Windows the installer and registry tools, on macOS ditto and
// codesign).
package update
