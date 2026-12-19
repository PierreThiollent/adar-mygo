package git

import (
	"context"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// RunOptions tune RunGit.
type RunOptions struct {
	// Dir is the working directory; required unless the command needs no repository (clone, version).
	Dir string
	// Input is written to git's stdin, which is then closed.
	Input []byte
	// Env are variables set over the base environment ("" unsets one).
	Env map[string]string
	// OKCodes are the exit codes taken for success (0 when empty).
	OKCodes []int
	// AllowFailure never makes a non-zero exit an error: the caller reads Result.Code.
	AllowFailure bool
	// Timeout kills git after this long (2 minutes when 0; network operations pass more, or a negative value
	// for none).
	Timeout time.Duration
	// OnProgress hears each progress line git writes to stderr (\r or \n terminated).
	OnProgress func(line string)
	// MaxBuffer is the most stdout kept (256 MB when 0); beyond it git is killed and Result.Truncated set.
	MaxBuffer int
}

// Result is what a git run printed and how it ended.
type Result struct {
	Stdout    string
	Stderr    string
	Code      int
	Truncated bool
}

// RunGit runs git with an argument array (never a shell) in a stable, English, non-interactive environment. A failure is a *shared.AdarError; a missing working directory is CodeNotFound, not CodeGitNotInstalled.
func RunGit(ctx context.Context, args []string, opts RunOptions) (Result, error) {
	// not ported
	return Result{}, nil
}

// ClassifyGitError tells what kind of failure git's stderr describes (a dirty worktree before a conflict).
func ClassifyGitError(stderr string) shared.AdarErrorCode {
	// not ported
	return ""
}

// GitError turns a failed run into an error with a message in plain language, keeping git's stderr.
func GitError(command string, r Result) *shared.AdarError {
	// not ported
	return nil
}

// StripGitPrefix removes the "error:" and "fatal:" prefixes of a line.
func StripGitPrefix(line string) string {
	// not ported
	return ""
}

// SummarizeGitOutput picks the line of git's output that says what happened, with the entries listed under it; ok is false when there is none.
func SummarizeGitOutput(text string, preferLast bool) (string, bool) {
	// not ported
	return "", false
}

// DedupeSentences removes sentences that repeat.
func DedupeSentences(text string) string {
	// not ported
	return ""
}

// FriendlyMessage explains a common failure in plain language.
func FriendlyMessage(code shared.AdarErrorCode, output string) (string, bool) {
	// not ported
	return "", false
}

// CommandDisplay shows a git command line with the credentials of URLs hidden.
func CommandDisplay(args []string) string {
	// not ported
	return ""
}

// ParseProgressPercent reads the percentage of a progress line.
func ParseProgressPercent(line string) (int, bool) {
	// not ported
	return 0, false
}
