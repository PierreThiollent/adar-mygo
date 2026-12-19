package backend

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
	// not ported
	return OpenPlan{}, errNotPorted
}

var _ = runtime.GOOS
