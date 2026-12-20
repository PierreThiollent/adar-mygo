package shared

import (
	"strings"
)

// CliStatus says whether the adar command is installed.
type CliStatus struct {
	// Available: the script exists in this build (false in the browser dev bridge or a broken bundle).
	Available bool `json:"available"`
	// Source is the absolute path of the bundled script.
	Source *string `json:"source"`
	// InstalledAt is where adar is linked to this build's script, when installed.
	InstalledAt *string `json:"installedAt"`
	// OnPath: the directory of InstalledAt is on the user's login-shell PATH.
	OnPath bool `json:"onPath"`
	// Conflict is an unrelated adar already where Adar would install (Force replaces it).
	Conflict *string `json:"conflict"`
}

// CliMethod is the name of a method of CliAPI on the invoke channel.
type CliMethod string

// The adar command's methods on the invoke channel.
const (
	CliMethodTakeOpenRequests CliMethod = "cliTakeOpenRequests"
	CliMethodStatus           CliMethod = "cliStatus"
	CliMethodInstall          CliMethod = "cliInstall"
	CliMethodUninstall        CliMethod = "cliUninstall"
)

// CliMethods lists CliAPI's methods.
var CliMethods = []CliMethod{CliMethodTakeOpenRequests, CliMethodStatus, CliMethodInstall, CliMethodUninstall}

// CliInstallOptions tunes CliAPI.CliInstall.
type CliInstallOptions struct {
	// Force replaces an unrelated adar that is in the way.
	Force bool `json:"force,omitempty"`
}

// CliAPI installs the adar command and hands over what it asked to open.
type CliAPI interface {
	// CliTakeOpenRequests returns the folders the app was asked to open (command line, Dock, launch arguments) that
	// the UI has not handled yet.
	CliTakeOpenRequests() ([]string, error)
	CliStatus() (CliStatus, error)
	// CliInstall links adar into PATH (asking for an administrator password only when no writable directory exists).
	CliInstall(opts CliInstallOptions) (CliStatus, error)
	CliUninstall() (CliStatus, error)
}

// OpenRepoFlag is the command-line argument that names a folder to open: --open-repo=<absolute path>.
const OpenRepoFlag = "--open-repo="

// ParseOpenRepoArgs returns the folders requested on a command line: only explicit --open-repo=<absolute path>
// arguments are honoured, once each.
func ParseOpenRepoArgs(argv []string) []string {
	var paths []string
	for _, arg := range argv {
		if p, ok := strings.CutPrefix(arg, OpenRepoFlag); ok && absoluteArg.MatchString(p) {
			paths = append(paths, p)
		}
	}
	return uniqueNames(paths)
}
