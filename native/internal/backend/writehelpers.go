package backend

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Helpers of the write side (src/main/git/write: util, gitignore, conflictParse, rebaseTodo, log, worktree).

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
	seen := make(map[string]bool, len(paths))
	list := make([]string, 0, len(paths))
	for _, p := range paths {
		switch {
		case p == "":
			return nil, invalidArgument("Invalid empty path")
		case strings.IndexByte(p, 0) >= 0:
			return nil, invalidArgument("Invalid path: contains a NUL character")
		case !filepath.IsLocal(p) || !IsInside(repo, filepath.Join(repo, p)):
			return nil, invalidArgument("Path is outside the repository: " + p)
		}
		if !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	return list, nil
}

// IsInside reports whether p is root or inside it.
func IsInside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsLocal(rel)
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
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// WriteLogFormat is the log format of the write side: fields and records NUL-separated.
const WriteLogFormat = "%H%x00%h%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%b"

// ParseWriteLog reads git log output in WriteLogFormat (records NUL-separated too).
func ParseWriteLog(out string) []shared.Commit {
	const n = 11
	parts := strings.Split(out, "\x00")
	var commits []shared.Commit
	for i := 0; i+n <= len(parts); i += n {
		// Records are NUL-separated too; git may write a newline after the separator.
		f := parts[i : i+n]
		sha := strings.TrimLeft(f[0], "\n")
		if !writeLogSHARe.MatchString(sha) {
			continue
		}
		at, _ := strconv.ParseInt(f[5], 10, 64) // 0 when git wrote none
		ct, _ := strconv.ParseInt(f[8], 10, 64)
		commits = append(commits, shared.Commit{
			SHA: sha, ShortSHA: f[1], Parents: strings.Fields(f[2]),
			AuthorName: f[3], AuthorEmail: f[4], AuthorDate: shared.UnixSeconds(at),
			CommitterName: f[6], CommitterEmail: f[7], CommitterDate: shared.UnixSeconds(ct),
			Subject: f[9], Body: strings.TrimRightFunc(f[10], unicode.IsSpace),
		})
	}
	return commits
}

var writeLogSHARe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// KindFromXY maps the XY of an unmerged path to its kind of conflict; ok is false for one that is not unmerged.
func KindFromXY(xy string) (shared.ConflictKind, bool) {
	k, ok := conflictKinds[xy]
	return k, ok
}

var conflictKinds = map[string]shared.ConflictKind{
	"UU": shared.ConflictBothModified, "AA": shared.ConflictBothAdded, "DD": shared.ConflictBothDeleted,
	"AU": shared.ConflictAddedByUs, "UA": shared.ConflictAddedByThem,
	"DU": shared.ConflictDeletedByUs, "UD": shared.ConflictDeletedByThem,
}

// KindFromStages tells the kind of conflict from the index stages a path has.
func KindFromStages(stages map[int]bool) shared.ConflictKind {
	base, ours, theirs := stages[1], stages[2], stages[3]
	switch {
	case ours && theirs && base:
		return shared.ConflictBothModified
	case ours && theirs:
		return shared.ConflictBothAdded
	case base && ours:
		return shared.ConflictDeletedByThem
	case base && theirs:
		return shared.ConflictDeletedByUs
	case ours:
		return shared.ConflictAddedByUs
	case theirs:
		return shared.ConflictAddedByThem
	}
	return shared.ConflictBothDeleted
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
	var list []UnmergedEntry
	for rec := range strings.SplitSeq(out, "\x00") {
		if m := unmergedRe.FindStringSubmatch(rec); m != nil {
			list = append(list, UnmergedEntry{Mode: m[1], SHA: m[2], Stage: int(m[3][0] - '0'), Path: m[4]})
		}
	}
	return list
}

var unmergedRe = regexp.MustCompile(`^(\d+) ([0-9a-f]+) ([0-3])\t((?s).*)$`)

// UnmergedXY finds the XY of path in git status --porcelain=v2 -z output; ok is false when it is not unmerged.
func UnmergedXY(status, path string) (string, bool) {
	for rec := range strings.SplitSeq(status, "\x00") {
		if !strings.HasPrefix(rec, "u ") {
			continue
		}
		// u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
		f := strings.SplitN(rec, " ", 11)
		if len(f) == 11 && f[10] == path {
			return f[1], true
		}
	}
	return "", false
}

// MergeSourceFromMessage reads the merged branch (or tag, or short commit) from MERGE_MSG.
func MergeSourceFromMessage(msg string) (string, bool) {
	first, _, _ := strings.Cut(msg, "\n")
	first = strings.TrimSpace(first)
	m := mergeSourceRe.FindStringSubmatch(first)
	if m == nil {
		return "", false
	}
	if strings.HasPrefix(first, "Merge commit") && len(m[1]) > 7 {
		return m[1][:7], true
	}
	return m[1], true
}

var (
	mergeSourceRe    = regexp.MustCompile(`^Merge (?:remote-tracking branch|branch|tag|commit) '([^']+)'`)
	mergeSourceURLRe = regexp.MustCompile(`^Merge (?:remote-tracking )?branch(?:es)? '[^']+' of (.+?)(?: into .+)?$`)
)

// MergeSourceURL reads the repository a branch was merged from ("Merge branch 'x' of <url>").
func MergeSourceURL(msg string) (string, bool) {
	first, _, _ := strings.Cut(msg, "\n")
	m := mergeSourceURLRe.FindStringSubmatch(strings.TrimSpace(first))
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// ResolveTodo checks an interactive rebase's plan against the commits it rebases: full SHAs, trusted subjects,
// every commit once, valid actions, no squash or fixup with nothing before it.
func ResolveTodo(todo []shared.RebaseTodoItem, commits []shared.Commit) ([]shared.RebaseTodoItem, error) {
	if len(todo) == 0 {
		return nil, invalidArgument("The rebase todo list is empty")
	}
	bySHA := make(map[string]shared.Commit, len(commits))
	for _, c := range commits {
		bySHA[strings.ToLower(c.SHA)] = c
	}
	used := map[string]bool{}
	out := make([]shared.RebaseTodoItem, 0, len(todo))
	for _, item := range todo {
		if !slices.Contains(rebaseActions, item.Action) {
			return nil, invalidArgument(fmt.Sprintf("Invalid rebase action: %s", item.Action))
		}
		if !todoSHARe.MatchString(item.SHA) {
			return nil, invalidArgument("Invalid commit in rebase todo: " + item.SHA)
		}
		wanted := strings.ToLower(item.SHA)
		c, ok := bySHA[wanted]
		if !ok {
			var matches []shared.Commit
			for _, x := range commits {
				if strings.HasPrefix(strings.ToLower(x.SHA), wanted) {
					matches = append(matches, x)
				}
			}
			if len(matches) > 1 {
				return nil, invalidArgument("Ambiguous commit in rebase todo: " + item.SHA)
			}
			if len(matches) == 0 {
				return nil, invalidArgument(fmt.Sprintf("Commit %s is not one of the commits being rebased", item.SHA[:min(10, len(item.SHA))]))
			}
			c = matches[0]
		}
		if used[c.SHA] {
			return nil, invalidArgument(fmt.Sprintf("Commit %s appears more than once in the rebase todo", c.ShortSHA))
		}
		used[c.SHA] = true
		out = append(out, shared.RebaseTodoItem{Action: item.Action, SHA: c.SHA, Subject: oneLine(c.Subject), Message: item.Message})
	}
	for _, c := range commits {
		if !used[c.SHA] {
			return nil, invalidArgument(fmt.Sprintf("The rebase todo is out of date: commit %s is missing (use \"drop\" to remove a commit)", c.ShortSHA))
		}
	}
	for _, it := range out {
		if it.Action == shared.RebaseDrop {
			continue
		}
		if it.Action == shared.RebaseSquash || it.Action == shared.RebaseFixup {
			return nil, invalidArgument(fmt.Sprintf("Cannot %s %s: there is no earlier commit to combine it with", it.Action, it.SHA[:7]))
		}
		break
	}
	return out, nil
}

var (
	rebaseActions = []shared.RebaseAction{shared.RebasePick, shared.RebaseReword, shared.RebaseEdit, shared.RebaseSquash, shared.RebaseFixup, shared.RebaseDrop}
	todoSHARe     = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)
	newlinesRe    = regexp.MustCompile(`[\r\n]+`)
)

// oneLine joins the lines of s with spaces.
func oneLine(s string) string { return strings.TrimSpace(newlinesRe.ReplaceAllString(s, " ")) }

// hasText reports whether s holds more than whitespace.
func hasText(s string) bool { return strings.TrimSpace(s) != "" }

// todoGroup is a commit kept (pick, reword, edit) with the squash, fixup and drop items after it, or a leading
// drop (base nil).
type todoGroup struct {
	base *shared.RebaseTodoItem
	tail []shared.RebaseTodoItem
	drop *shared.RebaseTodoItem
}

func groupTodo(items []shared.RebaseTodoItem) []todoGroup {
	var out []todoGroup
	for i := range items {
		it := &items[i]
		switch {
		case it.Action == shared.RebasePick || it.Action == shared.RebaseReword || it.Action == shared.RebaseEdit:
			out = append(out, todoGroup{base: it})
		case len(out) > 0 && out[len(out)-1].base != nil:
			out[len(out)-1].tail = append(out[len(out)-1].tail, *it)
		default: // a leading drop: ResolveTodo refused a leading squash or fixup
			out = append(out, todoGroup{drop: it})
		}
	}
	return out
}

func (g todoGroup) squashes() []shared.RebaseTodoItem {
	var out []shared.RebaseTodoItem
	for _, t := range g.tail {
		if t.Action == shared.RebaseSquash {
			out = append(out, t)
		}
	}
	return out
}

// message is what the combined commit of a group ends with; ok is false to keep what git makes.
func (g todoGroup) message(full map[string]string) (string, bool) {
	squashes := g.squashes()
	for i := len(squashes) - 1; i >= 0; i-- {
		if hasText(squashes[i].Message) {
			return squashes[i].Message, true
		}
	}
	rewordOK := g.base.Action == shared.RebaseReword && hasText(g.base.Message)
	if len(squashes) == 0 {
		return g.base.Message, rewordOK
	}
	of := func(it shared.RebaseTodoItem) string {
		if m, ok := full[it.SHA]; ok {
			return m
		}
		return it.Subject
	}
	first := of(*g.base)
	if rewordOK {
		first = g.base.Message
	}
	var parts []string
	for _, p := range append([]string{first}, func() []string {
		var m []string
		for _, s := range squashes {
			m = append(m, of(s))
		}
		return m
	}()...) {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "\n\n") + "\n", true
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
	line := func(cmd string, it shared.RebaseTodoItem) TodoStep {
		return TodoStep{Kind: "line", Text: strings.TrimRight(cmd+" "+it.SHA+" "+it.Subject, " ")}
	}
	var steps []TodoStep
	for _, g := range groupTodo(items) {
		if g.base == nil {
			steps = append(steps, line("drop", *g.drop))
			continue
		}
		cmd := "pick"
		if g.base.Action == shared.RebaseEdit {
			cmd = "edit"
		}
		steps = append(steps, line(cmd, *g.base))
		for _, t := range g.tail {
			if t.Action == shared.RebaseDrop {
				steps = append(steps, line("drop", t))
			} else {
				steps = append(steps, line("fixup", t))
			}
		}
		if m, ok := g.message(full); ok {
			steps = append(steps, TodoStep{Kind: "amend", Message: m})
		}
	}
	return steps
}

// MessagesNeeded lists the commits whose whole message BuildTodo needs.
func MessagesNeeded(items []shared.RebaseTodoItem) []string {
	var out []string
	for _, g := range groupTodo(items) {
		if g.base == nil {
			continue
		}
		squashes := g.squashes()
		if len(squashes) == 0 || slices.ContainsFunc(squashes, func(s shared.RebaseTodoItem) bool { return hasText(s.Message) }) {
			continue
		}
		if !(g.base.Action == shared.RebaseReword && hasText(g.base.Message)) {
			out = append(out, g.base.SHA)
		}
		for _, s := range squashes {
			out = append(out, s.SHA)
		}
	}
	return out
}
