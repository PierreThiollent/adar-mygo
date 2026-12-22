package system

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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

// pathMarker is printed around the PATH, whatever the shell's start-up files print themselves.
const pathMarker = "__ADAR_PATH_7f3a__"

// AddLoginShellPath adds the PATH of the user's login shell to Adar's: an app opened from the Finder has only the
// system's, and git's hooks need what nvm, rbenv and the like add. A shell that takes longer than ctx allows changes
// nothing.
func AddLoginShellPath(ctx context.Context) error {
	shell := os.Getenv("SHELL")
	if runtime.GOOS == "windows" || !filepath.IsAbs(shell) {
		return nil
	}
	cmd := exec.CommandContext(ctx, shell, "-ilc", `printf '%s%s%s' "$0" "$PATH" "$0"`, pathMarker)
	// A start-up file that waits for something in the background does not hold Adar.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("reading the PATH of %s: %w", shell, err)
	}
	login, ok := ExtractMarkedPath(string(out))
	if !ok {
		return fmt.Errorf("%s printed no PATH", shell)
	}
	return os.Setenv("PATH", MergePathLists(os.Getenv("PATH"), login, nil, ":"))
}

// ExtractMarkedPath reads the PATH a login shell printed between markers, whatever its rc files printed around it.
func ExtractMarkedPath(out string) (string, bool) {
	_, s, ok := strings.Cut(out, pathMarker)
	if !ok {
		return "", false
	}
	v, _, ok := strings.Cut(s, pathMarker)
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
