package main

import (
	"slices"
	"strings"
	"testing"
)

// checkArgs compares the parsed tokens, treating nil as an empty list.
func checkArgs(t *testing.T, parse func(string) ([]string, error), line string, want []string) {
	t.Helper()
	got, err := parse(line)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%q: got %q, %v; want %q", line, got, err, want)
	}
}

// TestSplitArgs covers splitArgs.
func TestSplitArgs(t *testing.T) {
	t.Run("splits on any whitespace and collapses runs", func(t *testing.T) {
		checkArgs(t, splitArgs, "  log   --oneline\t-n 5 ", []string{"log", "--oneline", "-n", "5"})
		checkArgs(t, splitArgs, "", []string{})
		checkArgs(t, splitArgs, "   ", []string{})
	})
	t.Run("handles single quotes literally", func(t *testing.T) {
		checkArgs(t, splitArgs, "commit -m 'fix: a \"quoted\" \\n thing'", []string{"commit", "-m", "fix: a \"quoted\" \\n thing"})
	})
	t.Run("handles double quotes with POSIX escapes", func(t *testing.T) {
		checkArgs(t, splitArgs, "commit -m \"say \\\"hi\\\" \\\\ \\$HOME \\`x\\`\"", []string{"commit", "-m", "say \"hi\" \\ $HOME `x`"})
		checkArgs(t, splitArgs, "\"a\\nb\"", []string{"a\\nb"})
	})
	t.Run("handles backslash escapes outside quotes", func(t *testing.T) {
		checkArgs(t, splitArgs, "add my\\ file.txt", []string{"add", "my file.txt"})
		checkArgs(t, splitArgs, "a\\\"b", []string{"a\"b"})
		checkArgs(t, splitArgs, "trailing\\", []string{"trailing\\"})
	})
	t.Run("treats backslash-newline as a line continuation", func(t *testing.T) {
		checkArgs(t, splitArgs, "log \\\n--oneline", []string{"log", "--oneline"})
	})
	t.Run("produces empty arguments for empty quotes", func(t *testing.T) {
		checkArgs(t, splitArgs, "commit -m \"\"", []string{"commit", "-m", ""})
		checkArgs(t, splitArgs, "config x ''", []string{"config", "x", ""})
		checkArgs(t, splitArgs, "\"\" ''", []string{"", ""})
	})
	t.Run("concatenates adjacent quoted and unquoted pieces", func(t *testing.T) {
		checkArgs(t, splitArgs, "a\"b c\"d'e f'g", []string{"ab cde fg"})
		checkArgs(t, splitArgs, "--format=\"%h %s\"", []string{"--format=%h %s"})
	})
	t.Run("reports unterminated quotes", func(t *testing.T) {
		for line, part := range map[string]string{"commit -m \"oops": "double quote", "commit -m 'oops": "single quote"} {
			if _, err := splitArgs(line); err == nil || !strings.Contains(err.Error(), part) {
				t.Errorf("%q: %v", line, err)
			}
		}
	})
	t.Run("does not expand variables or globs", func(t *testing.T) {
		checkArgs(t, splitArgs, "add *.ts $HOME", []string{"add", "*.ts", "$HOME"})
	})
}

// TestParseGitCommandLine covers parseGitCommandLine.
func TestParseGitCommandLine(t *testing.T) {
	t.Run("strips a leading git", func(t *testing.T) {
		checkArgs(t, parseGitCommandLine, "git status -sb", []string{"status", "-sb"})
		checkArgs(t, parseGitCommandLine, "status", []string{"status"})
		checkArgs(t, parseGitCommandLine, "git", []string{})
	})
	t.Run("only strips the first token", func(t *testing.T) {
		checkArgs(t, parseGitCommandLine, "git grep git", []string{"grep", "git"})
		checkArgs(t, parseGitCommandLine, "log git", []string{"log", "git"})
	})
	t.Run("propagates errors", func(t *testing.T) {
		if _, err := parseGitCommandLine("git commit -m \"x"); err == nil {
			t.Error("expected parse error")
		}
	})
}

// TestQuoteArgFormatCommand covers quoteArg / formatCommand.
func TestQuoteArgFormatCommand(t *testing.T) {
	t.Run("quotes only when needed and round-trips through splitArgs", func(t *testing.T) {
		eq(t, "plain", quoteArg("main"), "main")
		eq(t, "format", quoteArg("--format=%h"), "--format=%h")
		eq(t, "empty", quoteArg(""), "''")
		tricky := []string{"it's \"here\"", "a b", "", "$x", "back\\slash"}
		line := formatCommand(tricky)
		eq(t, "prefix", strings.HasPrefix(line, "git "), true)
		checkArgs(t, parseGitCommandLine, line, tricky)
	})
}

// TestConsoleHistory covers console history.
func TestConsoleHistory(t *testing.T) {
	t.Run("appends, de-duplicates and trims", func(t *testing.T) {
		eq(t, "append", pushHistory([]string{"a", "b"}, "c", 100), []string{"a", "b", "c"})
		eq(t, "append", pushHistory([]string{"a", "b", "c"}, "a", 100), []string{"b", "c", "a"})
		eq(t, "append", pushHistory([]string{"a"}, "   ", 100), []string{"a"})
		eq(t, "append", pushHistory([]string{"a", "b", "c"}, "d", 3), []string{"b", "c", "d"})
		eq(t, "append", pushHistory([]string{}, "  status  ", 100), []string{"status"})
	})
	t.Run("navigates like a shell and restores the draft", func(t *testing.T) {
		h := []string{"status", "log"}
		cursor := historyCursor{index: len(h)}
		value := "dra"
		for i, want := range []string{"log", "status", "status", "log", "dra", "dra"} {
			dir := -1
			if i >= 3 {
				dir = 1
			}
			cursor, value = navigateHistory(h, cursor, dir, value)
			eq(t, "text", value, want)
		}
	})
	t.Run("handles empty history", func(t *testing.T) {
		_, value := navigateHistory(nil, historyCursor{}, -1, "x")
		eq(t, "text", value, "x")
	})
}

// TestInteractiveReason covers interactiveReason.
func TestInteractiveReason(t *testing.T) {
	t.Run("blocks commands that need a terminal", func(t *testing.T) {
		for _, args := range [][]string{
			{"add", "-p"},
			{"add", "--patch", "file"},
			{"add", "-i"},
			{"checkout", "-p"},
			{"commit", "--interactive"},
			{"stash", "push", "-p"},
			{"stash", "-p"},
			{"rebase", "-i", "HEAD~3"},
			{"clean", "-di"},
			{"mergetool"},
			{"help", "log"},
		} {
			eq(t, strings.Join(args, " "), interactiveReason(args) != "", true)
		}
	})
	t.Run("allows regular commands", func(t *testing.T) {
		for _, args := range [][]string{
			{},
			{"status"},
			{"log", "-p"},
			{"stash", "show", "-p"},
			{"add", "."},
			{"checkout", "-b", "feature/p"},
			{"commit", "-m", "fix -p flag"},
			{"clean", "-fd"},
			{"rebase", "main"},
			{"help", "-a"},
		} {
			eq(t, strings.Join(args, " "), interactiveReason(args) != "", false)
		}
	})
}
