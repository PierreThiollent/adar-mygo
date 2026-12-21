package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// consoleRunner is the Git operation used by the console.
type consoleRunner interface {
	RunGit(repo string, args []string) (shared.GitCommandResult, error)
}

// consoleLineKind distinguishes commands, output, errors, exit statuses and notices.
type consoleLineKind string

const (
	consoleLineCmd  consoleLineKind = "cmd"
	consoleLineOut  consoleLineKind = "out"
	consoleLineErr  consoleLineKind = "err"
	consoleLineExit consoleLineKind = "exit"
	consoleLineInfo consoleLineKind = "info"
)

// consoleLine holds a command, output, error, exit status or informational message.
type consoleLine struct {
	id   int
	kind consoleLineKind
	text string
	code *int
}

// consoleState holds per-repository logs. MyGo signals will publish changes via c.Post.
type consoleState struct {
	nextID  int
	runner  consoleRunner
	logs    map[string][]consoleLine
	running map[string]bool
	open    bool
}

// runConsoleLine handles built-ins and runs noninteractive commands.
func (c *consoleState) runConsoleLine(repo, line string) bool {
	line = strings.TrimSpace(line)
	switch line {
	case "":
		return false
	case "clear", "cls":
		delete(c.logs, repo)
		return false
	case "exit":
		c.open = false
		return false
	}

	args, err := parseGitCommandLine(line)
	if err != nil {
		c.appendLine(repo, consoleLineErr, "Parse error: "+err.Error(), nil)
		return false
	}
	if len(args) == 0 {
		c.appendLine(repo, consoleLineInfo, "Type a git command, e.g. status, log --oneline -20, branch -vv", nil)
		return false
	}
	c.appendLine(repo, consoleLineCmd, redactHistoryEntry(formatCommand(args)), nil)
	if reason := interactiveReason(args); reason != "" {
		c.appendLine(repo, consoleLineInfo, reason, nil)
		return false
	}

	if c.running == nil {
		c.running = make(map[string]bool)
	}
	c.running[repo] = true
	defer func() { c.running[repo] = false }()
	result, err := c.runner.RunGit(repo, args)
	if err != nil {
		c.appendLine(repo, consoleLineErr, maskCredentials(shared.DescribeError(err)), nil)
		return true
	}
	c.appendOutput(repo, consoleLineOut, result.Stdout)
	c.appendOutput(repo, consoleLineErr, result.Stderr)
	c.appendLine(repo, consoleLineExit, fmt.Sprintf("exit %d", result.Code), &result.Code)
	return true
}

func (c *consoleState) appendOutput(repo string, kind consoleLineKind, text string) {
	if text == "" {
		return
	}
	if prefix, ok := strings.CutSuffix(text, "\n"); ok {
		text = strings.TrimSuffix(prefix, "\r")
	}
	c.appendLine(repo, kind, truncateBlock(maskCredentials(text), 400_000), nil)
}

func (c *consoleState) appendLine(repo string, kind consoleLineKind, text string, code *int) {
	const limit = 600
	if c.logs == nil {
		c.logs = make(map[string][]consoleLine)
	}
	c.nextID++
	lines := append(c.logs[repo], consoleLine{id: c.nextID, kind: kind, text: text, code: code})
	if len(lines) > limit {
		clear(lines[:len(lines)-limit])
		lines = lines[len(lines)-limit:]
	}
	c.logs[repo] = lines
}

// truncateBlock limits displayed output and reports omitted characters.
func truncateBlock(text string, limit int) string {
	limit = max(0, limit)
	if len(text) <= limit {
		return text
	}
	// Count UTF-16 units as the renderer does, but never split a UTF-8 rune.
	units, kept, cut := 0, 0, len(text)
	for i, r := range text {
		units += utf16.RuneLen(r)
		if units <= limit {
			kept = units
		} else if cut == len(text) {
			cut = i
		}
	}
	if cut == len(text) {
		return text
	}
	omitted := strconv.Itoa(units - kept)
	for i := len(omitted) - 3; i > 0; i -= 3 {
		omitted = omitted[:i] + "," + omitted[i:]
	}
	return text[:cut] + "\n… output truncated (" + omitted + " more characters)"
}
