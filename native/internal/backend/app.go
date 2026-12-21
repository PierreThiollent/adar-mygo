package backend

import (
	"os"
	"path/filepath"
	"regexp"
)

import "runtime"

// OpenPlan is how a path is opened when no editor command is set: never by running what a repository holds.
type OpenPlan struct {
	// Kind is "exec" (run Command, macOS's open), "spawn" (start Command without a shell), "openPath" (the
	// system's default app, for viewer types), "reveal" (show in its folder) or "refuse".
	Kind    string
	Command string
	Args    []string
	Path    string
	// Message says why a path is refused.
	Message string
}

// PlanOptions tune PlanDefaultOpen.
type PlanOptions struct {
	// CanOpenPath: the system can open a path with its default app safely (Windows, viewer types).
	CanOpenPath bool
}

// PlanDefaultOpen decides how path is opened on goos without an editor command, by the real file behind any
// link: macOS opens text in the text editor and reveals bundles, Windows uses Notepad (no cmd.exe), Linux refuses
// executables and launchers. A missing path or a dangling link is CodeNotFound.
func PlanDefaultOpen(path, goos string, opts PlanOptions) (OpenPlan, error) {
	real, e := filepath.EvalSymlinks(path)
	if e != nil {
		return OpenPlan{}, notFound("Not found: "+path, "")
	}
	fi, e := os.Stat(real)
	if e != nil {
		return OpenPlan{}, e
	}
	exec := fi.Mode()&0111 != 0
	viewer := fi.Mode().IsRegular() && regexp.MustCompile("(?i)[.](png|jpg|jpeg|gif|bmp|tif|tiff|webp|heic|heif|ico|icns|pdf)$").MatchString(real)
	switch goos {
	case "darwin":
		if fi.IsDir() {
			_, plist := os.Stat(filepath.Join(real, "Contents", "Info.plist"))
			if plist == nil || isDir(filepath.Join(real, "Contents", "MacOS")) || regexp.MustCompile("(?i)[.](app|appex|bundle|framework|plugin|workflow|action|pkg|mpkg|prefpane|saver|kext|qlgenerator|mdimporter|xpc|systemextension|dext|component|scptd|wdgt)$").MatchString(real) {
				return OpenPlan{Kind: "reveal", Path: real}, nil
			}
		}
		args := []string{real}
		if !fi.IsDir() && (!viewer || exec) {
			args = []string{"-t", real}
		}
		return OpenPlan{Kind: "exec", Command: "open", Args: args}, nil
	case "windows", "win32":
		if fi.IsDir() {
			return OpenPlan{Kind: "reveal", Path: real}, nil
		}
		if viewer && opts.CanOpenPath {
			return OpenPlan{Kind: "openPath", Path: real}, nil
		}
		return OpenPlan{Kind: "spawn", Command: "notepad.exe", Args: []string{real}}, nil
	}
	if fi.Mode().IsRegular() && (exec || regexp.MustCompile("(?i)[.](desktop|sh|bash|zsh|csh|ksh|fish|run|bin|appimage|jar|exe|msi|bat|cmd|com|flatpakref|flatpakrepo|snap|deb|rpm)$").MatchString(real)) {
		return OpenPlan{Kind: "refuse", Message: "Adar does not hand executable files to the system default app. Set Settings → Editor command to open \"" + filepath.Base(real) + "\"."}, nil
	}
	return OpenPlan{Kind: "spawn", Command: "xdg-open", Args: []string{real}}, nil
}

var _ = runtime.GOOS
