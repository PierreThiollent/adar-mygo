package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	runner  consoleRunner
	logs    map[string][]consoleLine
	running map[string]bool
	open    bool
}

// runConsoleLine handles built-ins and runs noninteractive commands.
func (c *consoleState) runConsoleLine(repo, line string) bool {
	// not ported
	return false
}

// truncateBlock limits displayed output and reports omitted characters.
func truncateBlock(text string, max int) string {
	// not ported
	return ""
}
