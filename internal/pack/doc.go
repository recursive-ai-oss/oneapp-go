// Package pack builds, installs and packages OneApp programs for the oneapp
// command: it reads a project's oneapp.json, runs the Go toolchain, writes
// desktop entries, .deb archives, AppImages, macOS bundles and disk images, and rebuilds a running
// program for hot reload.
//
// It is one of the two places in the module that start other programs
// (os/exec); the app host calls into it only in debug builds.
package pack
