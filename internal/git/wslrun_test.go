package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// fakeWSL stands in for wsl.exe where there is none: it runs what it is asked to in a folder standing for the
// distribution's root, and notes each call and the variables that crossed over.
const fakeWSL = `#!/bin/sh
echo "$*" >> "$FAKE_WSL_LOG"
if [ "$1" = --exec ]; then
	printf 'Ubuntu\n/home/me\n'
	exit 0
fi
dir=$4
shift 5
if [ "$dir" = "~" ]; then
	printf 'welcome\n__ADAR_WSL_ENV_5c1e__\nPATH=%s\0SSH_AUTH_SOCK=/run/agent\0' "$FAKE_WSL_PATH"
	exit 0
fi
echo "agent=$SSH_AUTH_SOCK index=$GIT_INDEX_FILE wslenv=$WSLENV" >> "$FAKE_WSL_LOG"
if [ -n "$FAKE_WSL_NO_GIT" ]; then
	echo "env: 'git': No such file or directory" >&2
	exit 127
fi
cd "$FAKE_WSL_ROOT$dir" && exec "$@"
`

// inFakeWSL makes this system Windows with WSL, for the test: the folder it returns is a repository of its Ubuntu, and
// calls reads what wsl.exe was asked.
func inFakeWSL(t *testing.T) (repo string, calls func() string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("wsl.exe is a script here: internal/backend tests the real one")
	}
	// Relative to the working directory, the share's path is a folder of that name.
	t.Chdir(t.TempDir())
	repo = `\\wsl.localhost\Ubuntu\home\me\repo`
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	root, bin := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "home/me/repo"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "log")
	t.Setenv("SystemRoot", "fake")
	if err := os.WriteFile(filepath.Join(bin, `fake\System32\wsl.exe`), []byte(fakeWSL), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_WSL_PATH", os.Getenv("PATH"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_WSL_ROOT", root)
	t.Setenv("FAKE_WSL_LOG", log)
	t.Setenv("SSH_AUTH_SOCK", "/windows/agent")
	currentOS, wslLogins = "windows", map[string]*wslLogin{}
	t.Cleanup(func() { currentOS, wslLogins = runtime.GOOS, map[string]*wslLogin{} })
	return repo, func() string {
		b, _ := os.ReadFile(log) // no call yet: no log
		return string(b)
	}
}

func TestRunGitInWSL(t *testing.T) {
	run := func(repo string, env map[string]string, args ...string) (Result, error) {
		return RunGit(context.Background(), args, RunOptions{Dir: repo, Env: env})
	}
	codeOf := func(err error) shared.AdarErrorCode {
		var e *shared.AdarError
		if !errors.As(err, &e) {
			return ""
		}
		return e.Code
	}

	t.Run("runs the distribution's git in its folder, with its login shell's PATH and agent read once", func(t *testing.T) {
		repo, calls := inFakeWSL(t)
		if _, err := run(repo, nil, "init", "-q", "-b", "main"); err != nil {
			t.Fatal(err)
		}
		r, err := run(repo, map[string]string{"GIT_INDEX_FILE": `C:\Temp\index`}, "symbolic-ref", "--short", "HEAD")
		if err != nil || strings.TrimSpace(r.Stdout) != "main" {
			t.Fatalf("%q, %v", r.Stdout, err)
		}
		log := calls()
		for _, want := range []string{
			"-d Ubuntu --cd /home/me/repo --exec env PATH=" + os.Getenv("FAKE_WSL_PATH") + " git -c core.quotepath=false",
			"agent=/run/agent index=/mnt/c/Temp/index wslenv=GIT_EDITOR:GIT_INDEX_FILE:",
		} {
			if !strings.Contains(log, want) {
				t.Errorf("no %q in %s", want, log)
			}
		}
		if n := strings.Count(log, "--cd ~"); n != 1 {
			t.Errorf("the login shell was asked %d times", n)
		}
	})

	t.Run("says git's failures as git does, and wsl.exe's own in words", func(t *testing.T) {
		repo, _ := inFakeWSL(t)
		if _, err := run(repo, nil, "rev-parse", "HEAD"); codeOf(err) != shared.CodeNotARepo {
			t.Errorf("no repository: %v", err)
		}
		t.Setenv("FAKE_WSL_NO_GIT", "1")
		if _, err := run(repo, nil, "status"); codeOf(err) != shared.CodeGitNotInstalled || !strings.Contains(err.Error(), "Git is not installed in Ubuntu (WSL)") {
			t.Errorf("no git: %v", err)
		}
		t.Setenv("SystemRoot", "nowhere")
		if _, err := run(repo, nil, "status"); codeOf(err) != shared.CodeGitNotInstalled || !strings.Contains(err.Error(), "WSL is not installed") {
			t.Errorf("no WSL: %v", err)
		}
		if _, err := run(`\\wsl.localhost\Ubuntu\gone`, nil, "status"); codeOf(err) != shared.CodeNotFound {
			t.Errorf("no folder: %v", err)
		}
	})

	t.Run("turns paths into the form each side reaches", func(t *testing.T) {
		repo, _ := inFakeWSL(t)
		for printed, want := range map[string]string{
			"/home/me/repo/.git": repo + `\.git`,
			"../..":              `\\wsl.localhost\Ubuntu\home`,
			"/mnt/c/code":        `C:\code`,
		} {
			if got := NativePath(repo, printed); got != want {
				t.Errorf("NativePath %s: %s", printed, got)
			}
		}
		if got, err := PathArg(repo, `C:\Temp\a b`); err != nil || got != "/mnt/c/Temp/a b" {
			t.Errorf("PathArg: %s, %v", got, err)
		}
		if _, err := PathArg(repo, `\\server\share`); codeOf(err) != shared.CodeInvalidArgument {
			t.Errorf("a network share: %v", err)
		}
		if got, err := PathArg("/home/me", "/tmp/x"); err != nil || got != "/tmp/x" {
			t.Errorf("outside WSL: %s, %v", got, err)
		}
	})

	t.Run("finds the default distribution's home folder", func(t *testing.T) {
		inFakeWSL(t)
		if got := WSLHomeFolder(); got != `\\wsl.localhost\Ubuntu\home\me` {
			t.Errorf("home: %s", got)
		}
		t.Setenv("SystemRoot", "nowhere")
		if got := WSLHomeFolder(); got != "" {
			t.Errorf("without WSL: %s", got)
		}
	})
}
