package git

// Running git inside a WSL distribution: its login environment, read once per distribution, and the paths that
// change form on the way in and out.

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

const (
	// wslLoginTimeout is how long a distribution's login shell has to answer: the first call may start WSL itself.
	wslLoginTimeout = 10 * time.Second
	// wslLoginRetry is how long a login shell that did not answer is left alone.
	wslLoginRetry = time.Minute
	// wslHomeTimeout is how long the default distribution has to name its home folder.
	wslHomeTimeout = 15 * time.Second
	// wslPipeDelay is how long the output of an ended wsl.exe is waited for, when what it started keeps it open.
	wslPipeDelay = 2 * time.Second
)

// currentOS is the system git runs on; tests make it Windows.
var currentOS = runtime.GOOS

// NativePath is a path git printed when run in dir, as this system writes it: C:/x/y as C:\x\y, a Linux path printed
// inside WSL as \\wsl.localhost\<distro>\… (or C:\… for /mnt/c/…). Relative paths are from dir.
func NativePath(dir, printed string) string {
	if loc, ok := WSLTarget(dir, currentOS); ok {
		return WSLToWindows(loc, printed)
	}
	p := filepath.FromSlash(printed)
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return filepath.Clean(p)
}

// PathArg is a path as an argument for git run in dir: unchanged, but inside WSL, which reaches it as a Linux path. A
// path the distribution cannot reach is an error.
func PathArg(dir, p string) (string, error) {
	loc, ok := WSLTarget(dir, currentOS)
	if !ok {
		return p, nil
	}
	linux, ok := WindowsToWSL(loc.Distro, p)
	if !ok {
		return "", &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: p + " cannot be reached from WSL (" + loc.Distro + ")", Code: shared.CodeInvalidArgument}}
	}
	return linux, nil
}

// environment is this process's environment.
func environment() map[string]string {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}
	return env
}

// environ is env as exec.Cmd takes it.
func environ(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// wslCommand is the command that runs git in a distribution, with extra over Adar's own variables ("" unsets).
func wslCommand(ctx context.Context, loc WSLLocation, args []string, extra map[string]string, login *WSLLoginEnv) (*exec.Cmd, error) {
	vars := make(map[string]*string, len(gitEnv)+len(extra))
	for k, v := range gitEnv {
		vars[k] = &v
	}
	for k, v := range extra {
		vars[k] = nil
		if v != "" {
			vars[k] = &v
		}
	}
	c, err := WSLGitCommand(loc, args, vars, login, environment())
	if err != nil {
		return nil, err
	}
	return wslProcess(ctx, c.File, c.Args, c.Env), nil
}

// wslProcess is a run of wsl.exe, started in the user's home: cmd.exe and others refuse a \\wsl.localhost folder.
func wslProcess(ctx context.Context, file string, args []string, env map[string]string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, file, args...)
	cmd.Env = environ(env)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	hideWindow(cmd)
	return cmd
}

// wslLogin is a distribution's login environment being read, then read: env is nil when it could not be.
type wslLogin struct {
	done chan struct{}
	env  *WSLLoginEnv
	at   time.Time
}

// stale reports whether the reading failed long enough ago to try again.
func (l *wslLogin) stale() bool {
	select {
	case <-l.done:
		return l.env == nil && time.Since(l.at) > wslLoginRetry
	default:
		return false
	}
}

var (
	wslLoginsMu sync.Mutex
	wslLogins   = map[string]*wslLogin{}
)

// wslLoginEnv is the login shell's PATH and SSH agent in distro, read once; nil when it did not answer in time: git
// then runs with WSL's own PATH.
func wslLoginEnv(ctx context.Context, distro string) *WSLLoginEnv {
	key := strings.ToLower(distro)
	wslLoginsMu.Lock()
	l := wslLogins[key]
	if l == nil || l.stale() {
		l = &wslLogin{done: make(chan struct{})}
		wslLogins[key] = l
		// Not ctx: the other commands waiting for it outlive this one.
		go func() {
			l.env, l.at = readWSLLogin(distro), time.Now()
			close(l.done)
		}()
	}
	wslLoginsMu.Unlock()
	select {
	case <-l.done:
		return l.env
	case <-ctx.Done():
		return nil
	}
}

// readWSLLogin asks distro's login shell for its environment.
func readWSLLogin(distro string) *WSLLoginEnv {
	ctx, cancel := context.WithTimeout(context.Background(), wslLoginTimeout)
	defer cancel()
	env := environment()
	// Keep start-up files from doing interactive things (oh-my-zsh updates, tmux).
	quiet := map[string]string{"DISABLE_AUTO_UPDATE": "true", "ZSH_TMUX_AUTOSTART": "false", "ZSH_TMUX_AUTOSTARTED": "true", "ADAR_RESOLVING_ENVIRONMENT": "1"}
	file := wslExecutable(env)
	maps.Copy(env, quiet)
	env["WSLENV"] = "DISABLE_AUTO_UPDATE:ZSH_TMUX_AUTOSTART:ZSH_TMUX_AUTOSTARTED:ADAR_RESOLVING_ENVIRONMENT"
	env["WSL_UTF8"] = "1"
	// The script is an argument of the login shell, never quoted into another.
	cmd := wslProcess(ctx, file, []string{"-d", distro, "--cd", "~", "--exec", "sh", "-c", `exec "${SHELL:-/bin/sh}" -ilc "$1"`, "sh", WSLLoginScript}, env)
	cmd.WaitDelay = wslPipeDelay
	out, _ := cmd.Output() // a profile that ends badly may have answered: the marker tells
	if login, ok := ParseWSLLoginEnv(string(out)); ok {
		return &login
	}
	return nil
}

// WSLHomeFolder is the home folder of WSL's default distribution as Windows reaches it (\\wsl.localhost\Ubuntu\home\me);
// "" elsewhere, or when WSL is not installed or has no distribution.
func WSLHomeFolder() string {
	if currentOS != "windows" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), wslHomeTimeout)
	defer cancel()
	env := environment()
	env["WSL_UTF8"] = "1"
	cmd := wslProcess(ctx, wslExecutable(env), []string{"--exec", "printenv", "WSL_DISTRO_NAME", "HOME"}, env)
	cmd.WaitDelay = wslPipeDelay
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	home, _ := HomeFromPrintenv(string(out)) // "" when it is not a home folder
	return home
}
