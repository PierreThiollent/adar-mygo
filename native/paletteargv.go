package main

import (
	"errors"
	"regexp"
	"strings"
)

// Keep the input span so history can mask a whole argument without reformatting
// its neighbours. A token can combine several quoted and unquoted pieces.
type consoleArg struct {
	value      string
	start, end int
}

func consoleSpace(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

func scanConsoleArgs(line string) ([]consoleArg, error) {
	var args []consoleArg
	var word strings.Builder
	var quote byte
	start := -1
	finish := func(end int) {
		if start >= 0 {
			args = append(args, consoleArg{word.String(), start, end})
			word.Reset()
			start = -1
		}
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if quote == 0 && consoleSpace(ch) {
			finish(i)
			continue
		}
		if ch == '\\' && quote != '\'' && i+1 < len(line) && line[i+1] == '\n' {
			i++ // A continuation alone does not start an argument.
			continue
		}
		if start < 0 {
			start = i
		}
		switch {
		case quote == 0 && (ch == '\'' || ch == '"'):
			quote = ch
		case quote != 0 && ch == quote:
			quote = 0
		case ch == '\\' && quote != '\'' && i+1 < len(line):
			next := line[i+1]
			if quote == 0 || strings.IndexByte("\"\\$`", next) >= 0 {
				i++
				ch = next
			}
			word.WriteByte(ch)
		default:
			word.WriteByte(ch)
		}
	}
	finish(len(line))
	switch quote {
	case '\'':
		return args, errors.New("unterminated single quote")
	case '"':
		return args, errors.New("unterminated double quote")
	}
	return args, nil
}

// splitArgs handles POSIX quoting without expansion or shell execution.
func splitArgs(line string) ([]string, error) {
	tokens, err := scanConsoleArgs(line)
	if err != nil {
		// The last token is incomplete. Keep only the complete arguments.
		tokens = tokens[:len(tokens)-1]
	}
	args := make([]string, len(tokens))
	for i, token := range tokens {
		args[i] = token.value
	}
	return args, err
}

func parseGitCommandLine(line string) ([]string, error) {
	args, err := splitArgs(line)
	if err == nil && len(args) > 0 && args[0] == "git" {
		args = args[1:]
	}
	return args, err
}

var plainConsoleArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./^~-]+$`)

func quoteArg(arg string) string {
	if plainConsoleArg.MatchString(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

func formatCommand(args []string) string {
	var line strings.Builder
	line.WriteString("git")
	for _, arg := range args {
		line.WriteByte(' ')
		line.WriteString(quoteArg(arg))
	}
	return line.String()
}

var shortConsoleFlags = regexp.MustCompile(`^-[a-zA-Z]+$`)

func hasConsoleFlag(args []string, flags ...string) bool {
	for _, arg := range args {
		for _, flag := range flags {
			if arg == flag || strings.HasPrefix(flag, "--") && strings.HasPrefix(arg, flag+"=") {
				return true
			}
			if len(flag) == 2 && shortConsoleFlags.MatchString(arg) && strings.Contains(arg, flag[1:]) {
				return true
			}
		}
	}
	return false
}

// interactiveReason explains commands that would wait for a terminal the console does not have.
func interactiveReason(args []string) string {
	if len(args) == 0 {
		return ""
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "add", "checkout", "restore", "reset", "stash", "commit":
		// stash show -p prints a diff rather than asking which hunks to stash.
		if cmd == "stash" && len(rest) > 0 {
			sub := rest[0]
			if sub != "" && !strings.HasPrefix(sub, "-") && sub != "push" && sub != "save" {
				return ""
			}
		}
		if hasConsoleFlag(rest, "--patch", "--interactive", "-p") {
			return "Interactive patch mode needs a terminal. Use the staging panel to stage hunks or lines."
		}
		if cmd == "add" && hasConsoleFlag(rest, "-i") {
			return "Interactive add needs a terminal. Use the staging panel instead."
		}
	case "clean":
		if hasConsoleFlag(rest, "--interactive", "-i") {
			return "Interactive clean needs a terminal."
		}
	case "rebase":
		if hasConsoleFlag(rest, "--interactive", "-i") {
			return "Interactive rebase runs in the graph: right-click a commit → Interactive rebase."
		}
	case "mergetool", "difftool", "gui", "citool", "gitk":
		return "git " + cmd + " opens an external interactive tool and is not supported here."
	case "help":
		if len(rest) > 0 && !hasConsoleFlag(rest, "-a", "--all", "-g", "--guides") {
			return "git help <command> opens a manual page; use “git <command> -h” for a summary."
		}
	case "credential":
		return "git credential reads from stdin and is not supported here."
	}
	return ""
}
