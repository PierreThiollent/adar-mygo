package system

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// admin.test.ts.

func TestAdminCommand(t *testing.T) {
	t.Run("asks for administrator privileges, with the prompt when given", func(t *testing.T) {
		var shell []string
		for _, l := range AdminAppleScript() {
			if strings.Contains(l, "do shell script") {
				shell = append(shell, l)
			}
		}
		if want := []string{"    do shell script cmd with administrator privileges", "    do shell script cmd with prompt (item 3 of argv) with administrator privileges"}; !slices.Equal(shell, want) {
			t.Errorf("got %q", shell)
		}
		argv := AdminCommand("echo \"$1\"", []string{"a b"}, AdminOptions{Background: true, Prompt: "Adar needs a password."}, true)
		if len(argv) < 4 || !slices.Equal(argv[len(argv)-4:], []string{"echo \"$1\"", "background", "Adar needs a password.", "a b"}) {
			t.Errorf("argv %q", argv)
		}
		if argv := AdminCommand("true", nil, AdminOptions{}, true); len(argv) < 3 || !slices.Equal(argv[len(argv)-3:], []string{"true", "wait", ""}) {
			t.Errorf("argv %q", argv)
		}
	})
}

func TestAdminError(t *testing.T) {
	t.Run("tells a cancelled dialog apart from a failure, keeping the reason", func(t *testing.T) {
		codeOf := func(err error) shared.AdarErrorCode {
			var e *shared.AdarError
			if errors.As(err, &e) {
				return e.Code
			}
			return ""
		}
		if c := codeOf(AdminError("0:310: execution error: User canceled. (-128)\n", errors.New("Command failed"), "x")); c != shared.CodeCancelled {
			t.Errorf("cancelled: %s", c)
		}
		wrong := AdminError("0:310: execution error: The administrator user name or password was incorrect. (-60005)\n", errors.New("Command failed"), "Could not get administrator rights to replace Adar")
		if codeOf(wrong) != shared.CodeUnknown || wrong.Error() != "Could not get administrator rights to replace Adar: The administrator user name or password was incorrect." {
			t.Errorf("wrong password: %v", wrong)
		}
		if err := AdminError("", errors.New("spawn ENOENT"), "No rights"); err == nil || err.Error() != "No rights" {
			t.Errorf("no osascript: %v", err)
		}
	})
}

func TestTheAppleScriptWithoutPrivileges(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	tmp := t.TempDir()
	run := func(t *testing.T, script string, args []string, background bool) {
		t.Helper()
		if out, err := exec.Command("/usr/bin/osascript", AdminCommand(script, args, AdminOptions{Background: background, Prompt: "unused here"}, false)...).CombinedOutput(); err != nil {
			t.Fatalf("osascript: %v %s", err, out)
		}
	}

	t.Run("passes every argument to the snippet as-is", func(t *testing.T) {
		out := filepath.Join(tmp, "args.txt")
		args := []string{"it's \"quoted\"", "$HOME `id` $(id)", "two\nlines", "-n", ""}
		run(t, `out="$1"; shift; for a in "$@"; do printf "%s\0" "$a"; done > "$out"`, append([]string{out}, args...), false)
		b, _ := os.ReadFile(out)
		got := strings.Split(string(b), "\x00")
		if len(got) == 0 || !slices.Equal(got[:len(got)-1], args) {
			t.Errorf("got %q", got)
		}
	})

	t.Run("returns at once for a background snippet, which keeps running", func(t *testing.T) {
		// The snippet only finishes after the call has returned (it waits for go, at most 10 s).
		goFile := filepath.Join(tmp, "go")
		done := filepath.Join(tmp, "done.txt")
		run(t, `i=0; while [ ! -e "$1" ] && [ "$i" -lt 100 ]; do i=$((i + 1)); sleep 0.1; done; [ -e "$1" ] && echo done > "$2"`, []string{goFile, done}, true)
		os.WriteFile(goFile, nil, 0o644)
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(done); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if b, _ := os.ReadFile(done); string(b) != "done\n" {
			t.Errorf("got %q", b)
		}
	})
}
