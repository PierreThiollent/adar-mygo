package main

import (
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// consoleFake records the Git invocation without starting a process.
type consoleFake struct {
	calls  int
	repo   string
	args   []string
	result shared.GitCommandResult
	err    error
}

// RunGit records the arguments and returns a configured response.
func (f *consoleFake) RunGit(repo string, args []string) (shared.GitCommandResult, error) {
	f.calls++
	f.repo = repo
	f.args = args
	return f.result, f.err
}

// consoleFixture creates an open console with empty logs.
func consoleFixture() (*consoleState, *consoleFake) {
	f := &consoleFake{}
	return &consoleState{runner: f, logs: map[string][]consoleLine{}, running: map[string]bool{}, open: true}, f
}

// consoleKinds returns log kinds in display order.
func consoleKinds(c *consoleState) []string {
	var out []string
	for _, l := range c.logs["/repo"] {
		out = append(out, string(l.kind))
	}
	return out
}

// checkConsoleText checks a line without assuming it exists.
func checkConsoleText(t *testing.T, c *consoleState, i int, want string) {
	t.Helper()
	lines := c.logs["/repo"]
	if len(lines) <= i {
		t.Errorf("missing line %d", i)
		return
	}
	eq(t, "line", lines[i].text, want)
}

// TestRunConsoleLine covers runConsoleLine.
func TestRunConsoleLine(t *testing.T) {
	t.Run("runs git with split args (leading git stripped) and logs output", func(t *testing.T) {
		c, f := consoleFixture()
		f.result = shared.GitCommandResult{Stdout: "On branch main\n", Stderr: "hint: x\n"}
		eq(t, "ran", c.runConsoleLine("/repo", `git commit -m "hello world"`), true)
		eq(t, "repo", f.repo, "/repo")
		eq(t, "args", f.args, []string{"commit", "-m", "hello world"})
		eq(t, "kinds", consoleKinds(c), []string{"cmd", "out", "err", "exit"})
		checkConsoleText(t, c, 0, "git commit -m 'hello world'")
		checkConsoleText(t, c, 1, "On branch main")
		checkConsoleText(t, c, 3, "exit 0")
		running, ok := c.running["/repo"]
		eq(t, "running", ok && !running, true)
	})
	t.Run("reports parse errors without running", func(t *testing.T) {
		c, f := consoleFixture()
		eq(t, "ran", c.runConsoleLine("/repo", `log "oops`), false)
		eq(t, "calls", f.calls, 0)
		eq(t, "kinds", consoleKinds(c), []string{"err"})
	})
	t.Run("blocks interactive commands", func(t *testing.T) {
		c, f := consoleFixture()
		eq(t, "ran", c.runConsoleLine("/repo", "add -p"), false)
		eq(t, "calls", f.calls, 0)
		eq(t, "kinds", consoleKinds(c), []string{"cmd", "info"})
	})
	t.Run("supports clear and exit built-ins", func(t *testing.T) {
		c, _ := consoleFixture()
		c.logs["/repo"] = []consoleLine{{kind: "out", text: "x"}}
		c.runConsoleLine("/repo", "clear")
		eq(t, "lines", len(consoleKinds(c)), 0)
		c.runConsoleLine("/repo", "exit")
		eq(t, "open", c.open, false)
	})
	t.Run("logs backend failures as stderr", func(t *testing.T) {
		c, f := consoleFixture()
		f.err = &shared.AdarError{Code: shared.CodeGitNotInstalled, Message: "spawn git ENOENT"}
		c.runConsoleLine("/repo", "status")
		eq(t, "kinds", consoleKinds(c), []string{"cmd", "err"})
		if lines := c.logs["/repo"]; len(lines) < 2 || !strings.Contains(lines[1].text, "ENOENT") {
			t.Error("missing backend error")
		}
	})
	t.Run("prompts for a command when only \"git\" is typed", func(t *testing.T) {
		c, _ := consoleFixture()
		c.runConsoleLine("/repo", "git")
		eq(t, "kinds", consoleKinds(c), []string{"info"})
	})
}

// TestTruncateBlock covers truncateBlock.
func TestTruncateBlock(t *testing.T) {
	t.Run("keeps short text and truncates long text with a note", func(t *testing.T) {
		eq(t, "short", truncateBlock("abc", 10), "abc")
		got := truncateBlock(strings.Repeat("x", 20), 10)
		eq(t, "prefix", strings.HasPrefix(got, strings.Repeat("x", 10)), true)
		eq(t, "note", strings.Contains(got, "10 more characters"), true)
	})
}
