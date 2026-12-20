package system

import (
	"os"
	"runtime"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// MergePathLists merges PATH lists: the existing order first, then the login shell's, then extra folders, once each.
func MergePathLists(current, login string, extra []string, sep string) string {
	// not ported
	return ""
}

// ExtractMarkedPath reads the PATH a login shell printed between markers, whatever its rc files printed around it.
func ExtractMarkedPath(out string) (string, bool) {
	// not ported
	return "", false
}

// EnsurePrivateDir makes dir owner-only (0700), tightening loose permissions; a link in its place is refused
// ("Unsafe temporary directory").
func EnsurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 || !ownedByMe(fi) {
		return &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Unsafe temporary directory: " + dir, Code: shared.CodeUnknown}}
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return os.Chmod(dir, 0o700)
	}
	return nil
}
