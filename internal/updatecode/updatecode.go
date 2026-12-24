// Package updatecode gives the development sample the short name of an update
// error that the harness answers. Package update sets it.
package updatecode

// Of returns the name of err ("DownloadMismatch"), "Failed" for an error of
// no known kind and "" for nil.
var Of func(err error) string
