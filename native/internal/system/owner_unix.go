//go:build unix

package system

import (
	"io/fs"
	"os"
	"syscall"
)

// ownedByMe reports whether the user running Adar owns the file.
func ownedByMe(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid()
}
