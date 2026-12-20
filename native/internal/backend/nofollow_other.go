//go:build !unix

package backend

import "os"

// readNoFollow reads a regular file (Windows has no O_NOFOLLOW; the caller looked at it with Lstat).
func readNoFollow(p string) ([]byte, error) { return os.ReadFile(p) }

// writeNoFollow writes a file (the caller removed a link in its place).
func writeNoFollow(p string, data []byte) error { return os.WriteFile(p, data, 0o666) }
