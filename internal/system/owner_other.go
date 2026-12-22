//go:build !unix

package system

import "io/fs"

// ownedByMe reports whether the user running Adar owns the file; Windows' per-user TEMP stands in for it.
func ownedByMe(fs.FileInfo) bool { return true }
