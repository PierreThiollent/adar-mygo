//go:build unix

package backend

import "syscall"

// A FIFO swapped in after Lstat must not block the window.
const nonblockingFile = syscall.O_NONBLOCK
