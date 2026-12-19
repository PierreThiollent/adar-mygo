// Package terminal runs the terminals of Adar: the user's shell in a pseudo-terminal, what its output says (see
// shared/terminal.go) and the files a terminal links to. It mirrors src/main/terminal.
package terminal

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// MaxImageBytes is the largest picture a terminal's link shows.
const MaxImageBytes = 20 * 1024 * 1024

// ReadTerminalImage reads a picture a terminal links to, by its full path and the type of the real file behind any
// link, to show it; ok is false for anything else.
func ReadTerminalImage(path string) (shared.TerminalImage, bool) {
	// not ported
	return shared.TerminalImage{}, false
}

// OpenableFile returns the real file behind path when it may be opened with its own app: a picture, a web page or a
// PDF, never a program or a script (CodeInvalidArgument), CodeNotFound when it is not there.
func OpenableFile(path string) (string, error) {
	// not ported
	return "", nil
}
