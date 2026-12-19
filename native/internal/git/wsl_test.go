package git

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// wsl.test.ts: path forms, the wsl.exe command and its environment, wsl.exe's failures.

var (
	ubuntu  = WSLLocation{Host: "wsl.localhost", Distro: "Ubuntu", Linux: "/home/me/repo"}
	winBase = map[string]string{"SystemRoot": `C:\Windows`, "Path": `C:\Windows\System32`}
)

func sp(s string) *string { return &s }

func TestParseWSLPath(t *testing.T) {
	t.Run("reads both UNC hosts, either slash, and normalises the Linux path", func(t *testing.T) {
		for in, want := range map[string]WSLLocation{
			`\\wsl.localhost\Ubuntu\home\me\repo`: ubuntu,
			`\\wsl$\Ubuntu-22.04\home\me\`:        {Host: "wsl$", Distro: "Ubuntu-22.04", Linux: "/home/me"},
			"//WSL.LOCALHOST/Debian/srv/./a/../b": {Host: "wsl.localhost", Distro: "Debian", Linux: "/srv/b"},
			`\\wsl.localhost\Ubuntu`:              {Host: "wsl.localhost", Distro: "Ubuntu", Linux: "/"},
			`\\wsl.localhost\Ubuntu\..\..\etc`:    {Host: "wsl.localhost", Distro: "Ubuntu", Linux: "/etc"},
		} {
			if got, ok := ParseWSLPath(in); !ok || got != want {
				t.Errorf("%s: %+v, %v", in, got, ok)
			}
		}
	})

	t.Run("ignores other paths and distribution names that could be options", func(t *testing.T) {
		// The TS test also refuses 42: Go's types rule it out.
		for _, p := range []string{`C:\Users\me\repo`, `\\server\share\repo`, "/home/me/repo", `\\wsl.localhost\-d\x`, `\\wsl.localhost\`, ""} {
			if got, ok := ParseWSLPath(p); ok {
				t.Errorf("%s: %+v", p, got)
			}
		}
	})

	t.Run("only means WSL on Windows", func(t *testing.T) {
		p := `\\wsl.localhost\Ubuntu\home\me\repo`
		if !IsWSLPath(p, "windows") || IsWSLPath(p, "darwin") {
			t.Error("IsWSLPath")
		}
		if got, ok := WSLTarget(p, "windows"); !ok || got != ubuntu {
			t.Errorf("windows: %+v", got)
		}
		if _, ok := WSLTarget(p, "linux"); ok {
			t.Error("linux")
		}
		if _, ok := WSLTarget("", "windows"); ok {
			t.Error("no folder")
		}
	})
}

func TestWSLPathForms(t *testing.T) {
	t.Run("turns what git prints into paths Windows reaches", func(t *testing.T) {
		for _, c := range []struct {
			loc     WSLLocation
			printed string
			want    string
		}{
			{ubuntu, "/home/me/repo/.git", `\\wsl.localhost\Ubuntu\home\me\repo\.git`},
			{ubuntu, ".git", `\\wsl.localhost\Ubuntu\home\me\repo\.git`},
			{ubuntu, "../other", `\\wsl.localhost\Ubuntu\home\me\other`},
			{WSLLocation{Host: "wsl$", Distro: "Ubuntu", Linux: "/home/me/repo"}, "/", `\\wsl$\Ubuntu\`},
			{ubuntu, "/mnt/c/Users/me/work", `C:\Users\me\work`},
			{ubuntu, "/mnt/d", `D:\`},
			// /mnt/wsl is WSL's own folder, not a drive.
			{ubuntu, "/mnt/wsl/x", `\\wsl.localhost\Ubuntu\mnt\wsl\x`},
		} {
			if got := WSLToWindows(c.loc, c.printed); got != c.want {
				t.Errorf("%s: %s, want %s", c.printed, got, c.want)
			}
		}
	})

	t.Run("round-trips through the share", func(t *testing.T) {
		unc := WSLUNCPath(ubuntu, "/home/me/a b/ñ")
		if unc != `\\wsl.localhost\Ubuntu\home\me\a b\ñ` {
			t.Errorf("unc %s", unc)
		}
		if back, ok := WindowsToWSL("Ubuntu", unc); !ok || back != "/home/me/a b/ñ" {
			t.Errorf("back %s", back)
		}
	})

	t.Run("turns Windows paths into what git inside the distribution reaches", func(t *testing.T) {
		for in, want := range map[string]string{
			`\\wsl$\ubuntu\home\me\wt`:                 "/home/me/wt",
			`C:\Users\me\AppData\Local\Temp\adar\todo`: "/mnt/c/Users/me/AppData/Local/Temp/adar/todo",
			"D:/x/../y":                      "/mnt/d/y",
			`C:\`:                            "/mnt/c",
			`\\wsl.localhost\Debian\home\me`: "",
			`\\server\share\x`:               "",
			`relative\path`:                  "",
		} {
			if got, ok := WindowsToWSL("Ubuntu", in); got != want || ok != (want != "") {
				t.Errorf("%s: %q, %v", in, got, ok)
			}
		}
	})
}

func TestWSLGitCommand(t *testing.T) {
	t.Run("runs git directly in the distribution, in the repository, with System32's wsl.exe", func(t *testing.T) {
		cmd, err := WSLGitCommand(ubuntu, []string{"status", "--porcelain"}, nil, nil, winBase)
		if err != nil || cmd.File != `C:\Windows\System32\wsl.exe` || !slices.Equal(cmd.Args, []string{"-d", "Ubuntu", "--cd", "/home/me/repo", "--exec", "git", "status", "--porcelain"}) ||
			cmd.Env["WSL_UTF8"] != "1" || cmd.Env["WSLENV"] != "" {
			t.Errorf("got %+v, %v", cmd, err)
		}
	})

	t.Run("sends only the variables Adar sets, through WSLENV, and the login PATH through env", func(t *testing.T) {
		cmd, err := WSLGitCommand(ubuntu, []string{"log"},
			map[string]*string{"LC_ALL": sp("C"), "GIT_TERMINAL_PROMPT": sp("0"), "GIT_OPTIONAL_LOCKS": nil, "DISPLAY": sp(":0"), "PATH": sp(`C:\x`), "BAD-NAME": sp("x")},
			&WSLLoginEnv{Path: "/home/me/.local/bin:/usr/bin", SSHAuthSock: "/tmp/ssh-x/agent.1"}, winBase)
		must := func(ok bool, what string) {
			if !ok {
				t.Errorf("%s: %+v", what, cmd)
			}
		}
		must(err == nil, "error")
		must(slices.Equal(cmd.Args, []string{"-d", "Ubuntu", "--cd", "/home/me/repo", "--exec", "env", "PATH=/home/me/.local/bin:/usr/bin", "git", "log"}), "args")
		// Go maps have no order: the variables of WSLENV are compared as a set.
		got := strings.Split(cmd.Env["WSLENV"], ":")
		slices.Sort(got)
		must(slices.Equal(got, []string{"GIT_TERMINAL_PROMPT", "LC_ALL", "SSH_AUTH_SOCK"}), "WSLENV")
		must(cmd.Env["SSH_AUTH_SOCK"] == "/tmp/ssh-x/agent.1", "SSH_AUTH_SOCK")
		must(cmd.Env["Path"] == `C:\Windows\System32`, "Path")
		_, display := cmd.Env["DISPLAY"]
		must(!display, "DISPLAY")
	})

	t.Run("translates path-valued variables and refuses ones the distribution cannot reach", func(t *testing.T) {
		cmd, err := WSLGitCommand(ubuntu, []string{"add", "--all"}, map[string]*string{"GIT_INDEX_FILE": sp(`C:\Temp\adar-review-1\index`)}, nil, winBase)
		if err != nil || cmd.Env["GIT_INDEX_FILE"] != "/mnt/c/Temp/adar-review-1/index" {
			t.Errorf("got %+v, %v", cmd.Env, err)
		}
		if _, err := WSLGitCommand(ubuntu, []string{"add"}, map[string]*string{"GIT_INDEX_FILE": sp(`\\server\share\index`)}, nil, winBase); err == nil || !strings.Contains(err.Error(), "cannot be reached") {
			t.Errorf("share: %v", err)
		}
	})

	t.Run("swaps the askpass helper for the WSL one, or drops it", func(t *testing.T) {
		askpass := func(wsl bool) map[string]*string {
			m := map[string]*string{
				"GIT_ASKPASS":         sp(`C:\Users\me\AppData\Roaming\Adar\askpass\askpass.sh`),
				"SSH_ASKPASS":         sp(`C:\Users\me\AppData\Roaming\Adar\askpass\askpass.sh`),
				"SSH_ASKPASS_REQUIRE": sp("force"),
				"ADAR_ASKPASS_PORT":   sp("5000"),
				"ADAR_ASKPASS_TOKEN":  sp("secret"),
			}
			if wsl {
				m[AskpassWSLEnv] = sp(`C:\Users\me\AppData\Roaming\Adar\askpass\askpass-wsl.sh`)
			}
			return m
		}
		names := func(env map[string]string) []string {
			n := strings.Split(env["WSLENV"], ":")
			slices.Sort(n)
			return n
		}
		wsl, err := WSLGitCommand(ubuntu, []string{"fetch"}, askpass(true), nil, winBase)
		if err != nil || wsl.Env["GIT_ASKPASS"] != "/mnt/c/Users/me/AppData/Roaming/Adar/askpass/askpass-wsl.sh" || wsl.Env["SSH_ASKPASS"] != wsl.Env["GIT_ASKPASS"] ||
			!slices.Equal(names(wsl.Env), []string{"ADAR_ASKPASS_PORT", "ADAR_ASKPASS_TOKEN", "GIT_ASKPASS", "SSH_ASKPASS", "SSH_ASKPASS_REQUIRE"}) {
			t.Errorf("wsl %+v, %v", wsl, err)
		}
		// The token travels in the environment, never on the command line.
		if strings.Contains(strings.Join(wsl.Args, " "), "secret") {
			t.Error("the token is on the command line")
		}
		none, _ := WSLGitCommand(ubuntu, []string{"fetch"}, askpass(false), nil, winBase)
		if !slices.Equal(names(none.Env), []string{"ADAR_ASKPASS_PORT", "ADAR_ASKPASS_TOKEN"}) {
			t.Errorf("none %+v", none.Env)
		}
	})

	t.Run("keeps an SSH agent the caller set or unset", func(t *testing.T) {
		login := &WSLLoginEnv{SSHAuthSock: "/tmp/agent"}
		if c, _ := WSLGitCommand(ubuntu, []string{"fetch"}, map[string]*string{"SSH_AUTH_SOCK": nil}, login, winBase); c.Env["WSLENV"] != "" {
			t.Errorf("unset: %q", c.Env["WSLENV"])
		}
		if c, _ := WSLGitCommand(ubuntu, []string{"fetch"}, nil, login, winBase); c.Env["WSLENV"] != "SSH_AUTH_SOCK" {
			t.Errorf("login: %q", c.Env["WSLENV"])
		}
	})
}

func TestWSLFailure(t *testing.T) {
	t.Run("names a missing git, a missing distribution, and leaves git's own exit codes alone", func(t *testing.T) {
		if f := WSLFailure("Ubuntu", 1, "<3>WSL (12) ERROR: CreateProcessEntryCommon:577: execvpe git failed 2\n", ""); f == nil || f.Code != shared.CodeGitNotInstalled {
			t.Errorf("execvpe: %+v", f)
		}
		if f := WSLFailure("Ubuntu", 127, "env: 'git': No such file or directory\n", ""); f == nil || f.Code != shared.CodeGitNotInstalled {
			t.Errorf("env: %+v", f)
		}
		gone := WSLFailure("Ubuntu", 4294967295, "", "There is no distribution with the supplied name.\r\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\r\n")
		if gone == nil || gone.Code != shared.CodeNotFound || gone.Message != "WSL could not run git in Ubuntu: There is no distribution with the supplied name." {
			t.Errorf("gone: %+v", gone)
		}
		for _, c := range []struct {
			code   int64
			stderr string
		}{{128, "fatal: not a git repository"}, {1, ""}} {
			if f := WSLFailure("Ubuntu", c.code, c.stderr, ""); f != nil {
				t.Errorf("%d %q: %+v", c.code, c.stderr, f)
			}
		}
	})
}

func TestWSLLoginEnvironment(t *testing.T) {
	t.Run("reads PATH and SSH_AUTH_SOCK after the marker, whatever the profile printed before", func(t *testing.T) {
		marker := strings.TrimPrefix(strings.Split(WSLLoginScript, ";")[0], "echo ")
		out := "Welcome to Ubuntu\nPATH=/fake\n" + marker + "\nHOME=/home/me\x00PATH=/home/me/bin:/usr/bin\x00SSH_AUTH_SOCK=/tmp/a b/agent\x00EMPTY=\x00"
		if got, ok := ParseWSLLoginEnv(out); !ok || got != (WSLLoginEnv{Path: "/home/me/bin:/usr/bin", SSHAuthSock: "/tmp/a b/agent"}) {
			t.Errorf("got %+v, %v", got, ok)
		}
		if got, ok := ParseWSLLoginEnv(marker + "\nHOME=/home/me\x00"); !ok || got != (WSLLoginEnv{}) {
			t.Errorf("nothing set: %+v, %v", got, ok)
		}
		if _, ok := ParseWSLLoginEnv("no marker"); ok {
			t.Error("no marker")
		}
	})

	t.Run("finds the default distribution's home folder", func(t *testing.T) {
		if got, ok := HomeFromPrintenv("Ubuntu\n/home/me\n"); !ok || got != `\\wsl.localhost\Ubuntu\home\me` {
			t.Errorf("got %q", got)
		}
		for _, in := range []string{"Ubuntu\r\n", ""} {
			if got, ok := HomeFromPrintenv(in); ok {
				t.Errorf("%q: %q", in, got)
			}
		}
		_ = reflect.DeepEqual
	})
}
