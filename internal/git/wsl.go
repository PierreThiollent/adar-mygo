package git

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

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

var (
	wslShare      = regexp.MustCompile(`(?i)^(?:\\\\|//)(wsl\.localhost|wsl\$)[\\/]+([^\\/]+)(?:[\\/]+(.*))?$`)
	wslDistro     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	wslDrive      = regexp.MustCompile(`^/mnt/([a-zA-Z])(?:/(.*))?$`)
	windowsDrive  = regexp.MustCompile(`^([a-zA-Z]):(?:[\\/](.*))?$`)
	wslVariable   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	wslGitMissing = regexp.MustCompile(`(?i)execvpe?\(?\s*(?:git|env)\)?\s[^\n]*failed|env: .?git.?: No such file or directory`)
)

// ParseWSLPath reads a \\wsl.localhost\ or \\wsl$\ path (either slash); ok is false for other paths and for
// distribution names that could be options.
func ParseWSLPath(p string) (WSLLocation, bool) {
	m := wslShare.FindStringSubmatch(strings.TrimSpace(p))
	if m == nil || !wslDistro.MatchString(m[2]) {
		return WSLLocation{}, false
	}
	linux := path.Clean("/" + strings.ReplaceAll(m[3], `\`, "/"))
	return WSLLocation{Host: strings.ToLower(m[1]), Distro: m[2], Linux: linux}, true
}

// IsWSLPath reports whether p is a WSL path on goos (only Windows has them).
func IsWSLPath(p, goos string) bool {
	_, ok := WSLTarget(p, goos)
	return ok
}

// WSLTarget is where git runs for a working directory on goos; ok is false outside WSL.
func WSLTarget(cwd, goos string) (WSLLocation, bool) {
	if goos != "windows" || cwd == "" {
		return WSLLocation{}, false
	}
	return ParseWSLPath(cwd)
}

// WSLUNCPath is the Windows path of a Linux path in a distribution.
func WSLUNCPath(loc WSLLocation, linux string) string {
	parts := strings.FieldsFunc(linux, func(r rune) bool { return r == '/' })
	return `\\` + loc.Host + `\` + loc.Distro + `\` + strings.Join(parts, `\`)
}

// WSLToWindows turns a path git printed (absolute or relative to loc) into one Windows reaches (/mnt/<drive>
// becomes the drive).
func WSLToWindows(loc WSLLocation, printed string) string {
	linux := path.Clean(printed)
	if !path.IsAbs(printed) {
		linux = path.Join(loc.Linux, printed)
	}
	if m := wslDrive.FindStringSubmatch(linux); m != nil {
		return strings.ToUpper(m[1]) + `:\` + strings.ReplaceAll(m[2], "/", `\`)
	}
	return WSLUNCPath(loc, linux)
}

// WindowsToWSL turns a Windows path into the one git inside distro reaches; ok is false for another
// distribution, a network share or a relative path.
func WindowsToWSL(distro, p string) (string, bool) {
	if loc, ok := ParseWSLPath(p); ok {
		if !strings.EqualFold(loc.Distro, distro) {
			return "", false
		}
		return loc.Linux, true
	}
	m := windowsDrive.FindStringSubmatch(p)
	if m == nil {
		return "", false
	}
	return path.Join("/mnt", strings.ToLower(m[1]), strings.ReplaceAll(m[2], `\`, "/")), true
}

// WSLGitCommand is how git runs in a distribution: wsl.exe -d <distro> --cd <dir> --exec [env PATH=…] git …,
// sending only vars (nil values unset) through WSLENV, path-valued ones translated, the askpass helper swapped for
// the WSL one; base is the Windows environment (SystemRoot, Path).
func WSLGitCommand(loc WSLLocation, gitArgs []string, vars map[string]*string, login *WSLLoginEnv, base map[string]string) (WSLCommand, error) {
	if !wslDistro.MatchString(loc.Distro) {
		return WSLCommand{}, fmt.Errorf("invalid WSL distribution name")
	}
	send := make(map[string]string)
	for k, v := range vars {
		if v == nil || !wslVariable.MatchString(k) || strings.EqualFold(k, "PATH") || strings.EqualFold(k, "WSLENV") {
			continue
		}
		switch k {
		case "DISPLAY", "ELECTRON_RUN_AS_NODE", AskpassWSLEnv:
			continue
		case "GIT_INDEX_FILE":
			linux, ok := WindowsToWSL(loc.Distro, *v)
			if !ok {
				return WSLCommand{}, fmt.Errorf("%s cannot be reached from WSL (%s)", *v, loc.Distro)
			}
			send[k] = linux
		default:
			send[k] = *v
		}
	}
	// Windows askpass binaries cannot run inside the distribution.
	var helper string
	if p := vars[AskpassWSLEnv]; p != nil {
		helper, _ = WindowsToWSL(loc.Distro, *p)
	}
	for _, k := range []string{"GIT_ASKPASS", "SSH_ASKPASS"} {
		if _, ok := send[k]; !ok {
			continue
		}
		if helper == "" {
			delete(send, k)
			delete(send, "SSH_ASKPASS_REQUIRE")
			continue
		}
		send[k] = helper
	}
	if _, set := vars["SSH_AUTH_SOCK"]; !set && login != nil && login.SSHAuthSock != "" {
		send["SSH_AUTH_SOCK"] = login.SSHAuthSock
	}

	// Keep the Windows PATH for wsl.exe. Only the login PATH goes to env.
	args := []string{"-d", loc.Distro, "--cd", loc.Linux, "--exec"}
	if login != nil && login.Path != "" {
		args = append(args, "env", "PATH="+login.Path)
	}
	args = append(args, "git")
	args = append(args, gitArgs...)
	env := make(map[string]string, len(base)+len(send)+2)
	maps.Copy(env, base)
	maps.Copy(env, send)
	env["WSLENV"] = strings.Join(slices.Sorted(maps.Keys(send)), ":")
	env["WSL_UTF8"] = "1"
	return WSLCommand{File: wslExecutable(base), Args: args, Env: env}, nil
}

// wslExecutable is System32's wsl.exe, never one found first in a repository's folder or on PATH.
func wslExecutable(env map[string]string) string {
	root := cmp.Or(env["SystemRoot"], env["SYSTEMROOT"], `C:\Windows`)
	return strings.TrimRight(strings.ReplaceAll(root, "/", `\`), `\`) + `\System32\wsl.exe`
}

// WSLFailure names what wsl.exe's own failures mean (git missing, distribution gone); nil for git's own exit.
func WSLFailure(distro string, code int64, stderr, stdout string) *shared.AdarErrorPayload {
	if code != 0 && wslGitMissing.MatchString(stderr) {
		return &shared.AdarErrorPayload{Code: shared.CodeGitNotInstalled, Message: fmt.Sprintf("Git is not installed in %s (WSL). Install it there (for example: sudo apt install git) and try again.", distro)}
	}
	if code != -1 && code != 4294967295 {
		return nil
	}
	message := "WSL could not run git in " + distro
	for line := range strings.SplitSeq(strings.ReplaceAll(stderr+"\n"+stdout, "\x00", ""), "\n") {
		if detail := strings.TrimSpace(line); detail != "" {
			message += ": " + detail
			break
		}
	}
	return &shared.AdarErrorPayload{Code: shared.CodeNotFound, Message: message}
}

// ParseWSLLoginEnv reads PATH and SSH_AUTH_SOCK after WSLLoginScript's marker; ok is false without the marker.
func ParseWSLLoginEnv(out string) (WSLLoginEnv, bool) {
	_, records, ok := strings.Cut(out, wslEnvMark+"\n")
	if !ok {
		return WSLLoginEnv{}, false
	}
	var env WSLLoginEnv
	for record := range strings.SplitSeq(records, "\x00") {
		k, v, ok := strings.Cut(record, "=")
		if !ok {
			continue
		}
		switch k {
		case "PATH":
			env.Path = strings.TrimSpace(v)
		case "SSH_AUTH_SOCK":
			env.SSHAuthSock = strings.TrimSpace(v)
		}
	}
	return env, true
}

// HomeFromPrintenv reads "<distro>\n<home>" (the default distribution's name and home) as a Windows path.
func HomeFromPrintenv(out string) (string, bool) {
	distro, rest, _ := strings.Cut(strings.ReplaceAll(out, "\x00", ""), "\n")
	home, _, _ := strings.Cut(rest, "\n")
	distro = strings.TrimSpace(distro)
	home = strings.TrimSpace(home)
	if !wslDistro.MatchString(distro) || !path.IsAbs(home) {
		return "", false
	}
	return WSLUNCPath(WSLLocation{Host: "wsl.localhost", Distro: distro}, home), true
}
