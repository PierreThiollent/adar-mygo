package backend

import (
	"os"
	"runtime"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/PierreThiollent/adar-mygo/internal/system"
)

// cliDirs are where the adar command goes: Homebrew's folder on Apple Silicon, else the system's own.
var cliDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// cliScript is a platform that ships the adar script.
type cliScript interface{ CliScript() string }

// cliSource is the script the command links to; "" where Adar has none (it is macOS's).
func (b *Backend) cliSource() string {
	p, ok := b.opts.Platform.(cliScript)
	if !ok || runtime.GOOS != "darwin" {
		return ""
	}
	return p.CliScript()
}

// CliStatus says whether the adar command is installed.
func (b *Backend) CliStatus() (shared.CliStatus, error) {
	return system.CliStatus(b.cliSource(), cliDirs, os.Getenv("PATH"))
}

// CliInstall links adar into a folder of the PATH.
func (b *Backend) CliInstall(opts shared.CliInstallOptions) (shared.CliStatus, error) {
	return system.InstallCli(b.cliSource(), opts.Force, cliDirs, os.Getenv("PATH"))
}

// CliUninstall removes the adar command.
func (b *Backend) CliUninstall() (shared.CliStatus, error) {
	return system.UninstallCli(b.cliSource(), cliDirs, os.Getenv("PATH"))
}
