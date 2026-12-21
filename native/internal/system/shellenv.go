package system

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// MergePathLists merges PATH lists: the existing order first, then the login shell's, then extra folders, once each.
func MergePathLists(current, login string, extra []string, sep string) string {
	seen := map[string]bool{}
	var paths []string
	for _, list := range [][]string{strings.Split(current, sep), strings.Split(login, sep), extra} {
		for _, p := range list {
			if p != "" && !seen[p] {
				paths = append(paths, p)
				seen[p] = true
			}
		}
	}
	return strings.Join(paths, sep)
}

// DesktopToolPath adds common user and package-manager binaries to the PATH of a desktop launch.
func DesktopToolPath(current, home string) string {
	extra := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if filepath.IsAbs(home) {
		extra = append(extra, filepath.Join(home, ".local", "bin"))
	}
	return MergePathLists(current, "", extra, ":")
}

// AddDesktopToolPath makes tools installed by the user available to a macOS app opened from Finder.
func AddDesktopToolPath() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	home, _ := os.UserHomeDir() // Homebrew fallbacks still apply when home cannot be resolved.
	return os.Setenv("PATH", DesktopToolPath(os.Getenv("PATH"), home))
}

// ExtractMarkedPath reads the PATH a login shell printed between markers, whatever its rc files printed around it.
func ExtractMarkedPath(out string) (string, bool) {
	const marker = "__ADAR_PATH_7f3a__"
	_, s, ok := strings.Cut(out, marker)
	if !ok {
		return "", false
	}
	v, _, ok := strings.Cut(s, marker)
	if !ok {
		return "", false
	}
	return v, true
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
