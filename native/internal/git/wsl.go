package git

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// Repositories inside WSL (Windows): \\wsl.localhost\<distro>\… or \\wsl$\<distro>\… run the distribution's own git
// through System32's wsl.exe, with no shell; only the variables Adar sets cross over (WSLENV).

// WSLLocation is a path inside a WSL distribution.
type WSLLocation struct {
	// Host is the UNC host as the path gave it: "wsl.localhost" (Windows 11, recent WSL) or "wsl$" (older).
	Host string
	// Distro is the distribution's name ("Ubuntu", "Ubuntu-22.04", "Debian"…).
	Distro string
	// Linux is the path inside it, clean and absolute.
	Linux string
}

// WSLLoginEnv is what the distribution's login shell sets that git needs ("" when unset).
type WSLLoginEnv struct {
	// Path is PATH (credential helpers such as gh, git-lfs, a newer git in ~/.local/bin).
	Path string
	// SSHAuthSock is the SSH agent started by the shell's profile (keychain, ssh-agent in ~/.bashrc).
	SSHAuthSock string
}

// WSLCommand is the program, arguments and environment that run git in a distribution.
type WSLCommand struct {
	File string
	Args []string
	Env  map[string]string
}

// AskpassWSLEnv names the variable holding the askpass helper git inside WSL runs instead.
const AskpassWSLEnv = "ADAR_ASKPASS_WSL"

// WSLLoginScript prints a marker, then the login environment (NUL-separated).
var WSLLoginScript = "echo " + wslEnvMark + "; exec env -0"

// wslEnvMark marks where the environment starts in WSLLoginScript's output.
const wslEnvMark = "__ADAR_WSL_ENV_5c1e__"

// ParseWSLPath reads a \\wsl.localhost\ or \\wsl$\ path (either slash); ok is false for other paths and for
// distribution names that could be options.
func ParseWSLPath(p string) (WSLLocation, bool) {
	// not ported
	return WSLLocation{}, false
}

// IsWSLPath reports whether p is a WSL path on goos (only Windows has them).
func IsWSLPath(p, goos string) bool {
	// not ported
	return false
}

// WSLTarget is where git runs for a working directory on goos; ok is false outside WSL.
func WSLTarget(cwd, goos string) (WSLLocation, bool) {
	// not ported
	return WSLLocation{}, false
}

// WSLUNCPath is the Windows path of a Linux path in a distribution.
func WSLUNCPath(loc WSLLocation, linux string) string {
	// not ported
	return ""
}

// WSLToWindows turns a path git printed (absolute or relative to loc) into one Windows reaches (/mnt/<drive>
// becomes the drive).
func WSLToWindows(loc WSLLocation, printed string) string {
	// not ported
	return ""
}

// WindowsToWSL turns a Windows path into the one git inside distro reaches; ok is false for another
// distribution, a network share or a relative path.
func WindowsToWSL(distro, p string) (string, bool) {
	// not ported
	return "", false
}

// WSLGitCommand is how git runs in a distribution: wsl.exe -d <distro> --cd <dir> --exec [env PATH=…] git …,
// sending only vars ("" values unset) through WSLENV, path-valued ones translated, the askpass helper swapped for
// the WSL one; base is the Windows environment (SystemRoot, Path).
func WSLGitCommand(loc WSLLocation, gitArgs []string, vars map[string]*string, login *WSLLoginEnv, base map[string]string) (WSLCommand, error) {
	// not ported
	return WSLCommand{}, nil
}

// WSLFailure names what wsl.exe's own failures mean (git missing, distribution gone); nil for git's own exit.
func WSLFailure(distro string, code int64, stderr, stdout string) *shared.AdarErrorPayload {
	// not ported
	return nil
}

// ParseWSLLoginEnv reads PATH and SSH_AUTH_SOCK after WSLLoginScript's marker; ok is false without the marker.
func ParseWSLLoginEnv(out string) (WSLLoginEnv, bool) {
	// not ported
	return WSLLoginEnv{}, false
}

// HomeFromPrintenv reads "<distro>\n<home>" (the default distribution's name and home) as a Windows path.
func HomeFromPrintenv(out string) (string, bool) {
	// not ported
	return "", false
}
