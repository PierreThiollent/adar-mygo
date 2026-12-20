package backend

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Helpers of the write side (src/main/git/write: util, gitignore, conflictParse, rebaseTodo, log, worktree).

// ParseApplyNumstatZ lists every path of git apply --numstat -z, binary entries and rename pairs included, once
// each.
func ParseApplyNumstatZ(out string) []string {
	// not ported
	return nil
}

// AppendIgnorePattern adds pattern to a .gitignore's content (nil: no file yet) on a line of its own, keeping its
// line endings; ok is false when the pattern is already there.
func AppendIgnorePattern(content *string, pattern string) (string, bool) {
	// not ported
	return "", false
}

// NormalizeIgnorePattern trims a pattern; ok is false for an empty one or one of several lines.
func NormalizeIgnorePattern(p string) (string, bool) {
	// not ported
	return "", false
}

// Arg checks a value handed to git: not empty, no control characters, not starting with "-" (what names the
// value in the error, "ref").
func Arg(v, what string) (string, error) {
	switch {
	case v == "":
		return "", invalidArgument("Missing " + what)
	case controlCharsRe.MatchString(v):
		return "", invalidArgument("Invalid " + what + ": contains control characters")
	case strings.HasPrefix(v, "-"):
		return "", invalidArgument(fmt.Sprintf("Invalid %s: %q must not start with \"-\"", what, v))
	}
	return v, nil
}

var controlCharsRe = regexp.MustCompile(`[\x00-\x1f\x7f]`)

// NameArg checks a name handed to git as Arg does, and refuses whitespace.
func NameArg(v, what string) (string, error) {
	v, err := Arg(v, what)
	if err != nil {
		return "", err
	}
	if strings.ContainsFunc(v, unicode.IsSpace) {
		return "", invalidArgument(fmt.Sprintf("Invalid %s: %q must not contain spaces", what, v))
	}
	return v, nil
}

// RepoPaths checks that paths stay inside repo and returns them once each.
func RepoPaths(repo string, paths []string) ([]string, error) {
	// not ported
	return nil, errNotPorted
}

// IsInside reports whether p is root or inside it.
func IsInside(root, p string) bool {
	// not ported
	return false
}

// SplitRemoteRef splits a remote branch into its remote, the longest known name first, and its branch.
func SplitRemoteRef(ref string, remotes []string) (remote, branch string, ok bool) {
	best := ""
	for _, r := range remotes {
		if strings.HasPrefix(ref, r+"/") && len(ref) > len(r)+1 && len(r) > len(best) {
			best = r
		}
	}
	if best == "" {
		return "", "", false
	}
	return best, ref[len(best)+1:], true
}

// ShellQuote quotes s for sh.
func ShellQuote(s string) string {
	// not ported
	return ""
}

// WriteLogFormat is the log format of the write side: fields and records NUL-separated.
const WriteLogFormat = "%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%b"

// ParseWriteLog reads git log output in WriteLogFormat (records NUL-separated too).
func ParseWriteLog(out string) []shared.Commit {
	// not ported
	return nil
}

// KindFromXY maps the XY of an unmerged path to its kind of conflict; ok is false for one that is not unmerged.
func KindFromXY(xy string) (shared.ConflictKind, bool) {
	// not ported
	return "", false
}

// KindFromStages tells the kind of conflict from the index stages a path has.
func KindFromStages(stages map[int]bool) shared.ConflictKind {
	// not ported
	return ""
}

// UnmergedEntry is a line of git ls-files -u -z.
type UnmergedEntry struct {
	Mode  string
	SHA   string
	Stage int
	Path  string
}

// ParseUnmergedEntries reads git ls-files -u -z.
func ParseUnmergedEntries(out string) []UnmergedEntry {
	// not ported
	return nil
}

// UnmergedXY finds the XY of path in git status --porcelain=v2 -z output; ok is false when it is not unmerged.
func UnmergedXY(status, path string) (string, bool) {
	// not ported
	return "", false
}

// MergeSourceFromMessage reads the merged branch (or tag, or short commit) from MERGE_MSG.
func MergeSourceFromMessage(msg string) (string, bool) {
	// not ported
	return "", false
}

// MergeSourceURL reads the repository a branch was merged from ("Merge branch 'x' of <url>").
func MergeSourceURL(msg string) (string, bool) {
	// not ported
	return "", false
}

// ResolveTodo checks an interactive rebase's plan against the commits it rebases: full SHAs, trusted subjects,
// every commit once, valid actions, no squash or fixup with nothing before it.
func ResolveTodo(todo []shared.RebaseTodoItem, commits []shared.Commit) ([]shared.RebaseTodoItem, error) {
	// not ported
	return nil, errNotPorted
}

// TodoStep is a step of a rebase todo: a line of it, or an amend of the commit before with a message.
type TodoStep struct {
	// Kind is "line" or "amend".
	Kind    string
	Text    string
	Message string
}

// BuildTodo writes the todo of a resolved plan; full holds each commit's whole message, for combined ones.
func BuildTodo(items []shared.RebaseTodoItem, full map[string]string) []TodoStep {
	// not ported
	return nil
}

// MessagesNeeded lists the commits whose whole message BuildTodo needs.
func MessagesNeeded(items []shared.RebaseTodoItem) []string {
	// not ported
	return nil
}
