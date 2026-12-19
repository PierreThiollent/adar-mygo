package system

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// The adar command (macOS): a link, in a folder on the user's PATH, to the script inside Adar's bundle
// (Contents/Resources/bin/adar), which opens a folder or a file with Adar.

// Existing is what is already where adar would be installed.
type Existing struct {
	// Kind is "none", "ours" (a link to an Adar's script) or "other".
	Kind   string
	Detail string
}

// DirState is a folder adar could be installed in.
type DirState struct {
	Dir      string
	Exists   bool
	Writable bool
	Existing Existing
}

// InstallPlan is where adar goes, and whether that needs an administrator; or the conflict that stops it.
type InstallPlan struct {
	Dir        string
	NeedsAdmin bool
	Conflict   string
}

// PlanInstall picks the folder: an existing install of ours first, else the first writable folder, else
// /usr/local/bin as an administrator; never over an unrelated adar unless force.
func PlanInstall(dirs []DirState, force bool) InstallPlan {
	// not ported
	return InstallPlan{}
}

// CliStatus says whether source (this build's script) is installed in one of dirs, and whether that folder is on
// pathEnv.
func CliStatus(source string, dirs []string, pathEnv string) (shared.CliStatus, error) {
	// not ported
	return shared.CliStatus{}, nil
}

// InstallCli links adar to source in the folder PlanInstall picks (refusing temporary app locations and, without
// force, an unrelated adar).
func InstallCli(source string, force bool, dirs []string, pathEnv string) (shared.CliStatus, error) {
	// not ported
	return shared.CliStatus{}, nil
}

// UninstallCli removes adar where it is a link of ours, never anything else.
func UninstallCli(source string, dirs []string, pathEnv string) (shared.CliStatus, error) {
	// not ported
	return shared.CliStatus{}, nil
}
