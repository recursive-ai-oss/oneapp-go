//go:build !unix

package harness

import "os"

// ownedByMe: without Unix ownership the folder name alone decides.
func ownedByMe(os.FileInfo) bool { return true }

// openToOthers is false: these systems report no permission bits for a folder
// (os.FileMode on Windows says 0777 for every directory); the user's temp
// folder is private by its access list.
func openToOthers(os.FileInfo) bool { return false }
