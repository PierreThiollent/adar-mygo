// Package terminal runs the terminals of Adar: the user's shell in a pseudo-terminal, what its output says (see
// shared/terminal.go) and the files a terminal links to. It mirrors src/main/terminal.
package terminal

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// MaxImageBytes is the largest picture a terminal's link shows.
const MaxImageBytes = 25 * 1024 * 1024

// ReadTerminalImage reads a picture a terminal links to, by its full path and the type of the real file behind any
// link, to show it; ok is false for anything else.
func ReadTerminalImage(path string) (shared.TerminalImage, bool) {
	p, e := OpenableFile(path)
	if e != nil {
		return shared.TerminalImage{}, false
	}
	kind := images[strings.ToLower(filepath.Ext(p))]
	if kind == "" {
		return shared.TerminalImage{}, false
	}
	f, e := os.Open(p)
	if e != nil {
		return shared.TerminalImage{}, false
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, MaxImageBytes+1))
	if e != nil || len(data) > MaxImageBytes {
		return shared.TerminalImage{}, false
	}
	return shared.TerminalImage{URL: "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), Size: int64(len(data))}, true
}

var images = map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".gif": "gif", ".webp": "webp", ".svg": "svg+xml", ".bmp": "bmp", ".avif": "avif", ".ico": "x-icon"}

func terminalError(code shared.AdarErrorCode, msg string) error {
	return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Code: code, Message: msg}}
}

// OpenableFile returns the real file behind path when it may be opened with its own app: a picture, a web page or a
// PDF, never a program or a script (CodeInvalidArgument), CodeNotFound when it is not there.
func OpenableFile(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return "", terminalError(shared.CodeInvalidArgument, "Expected a full path")
	}
	real, e := filepath.EvalSymlinks(path)
	if e != nil {
		return "", terminalError(shared.CodeNotFound, "File not found")
	}
	fi, e := os.Stat(real)
	if e != nil {
		return "", e
	}
	ext := strings.ToLower(filepath.Ext(real))
	if fi.Mode().IsRegular() && (images[ext] != "" || slices.Contains([]string{".tif", ".tiff", ".heic", ".html", ".htm", ".pdf"}, ext)) {
		return real, nil
	}
	return "", terminalError(shared.CodeInvalidArgument, "Expected a picture, web page or PDF")
}
