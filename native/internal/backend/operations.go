package backend

// Merge, rebase, cherry-pick, revert, the continue, abort and skip of an operation in progress, and the
// interactive rebase (src/main/git/write/operations.ts and interactive.ts).

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/PierreThiollent/adar-mygo/native/internal/system"
)

// InteractiveRebaseMarker is the file, in the worktree's git dir, that marks a rebase started by Adar's
// interactive rebase; removed once no rebase is in progress any more.
const InteractiveRebaseMarker = interactiveRebaseMarker

// The states that mean an operation of each family is still in progress.
var (
	mergeFamily      = []shared.RepoOperationState{shared.RepoOperationStateMerge}
	rebaseFamily     = []shared.RepoOperationState{shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive}
	cherryPickFamily = []shared.RepoOperationState{shared.RepoOperationStateCherryPick}
	revertFamily     = []shared.RepoOperationState{shared.RepoOperationStateRevert}
	amFamily         = []shared.RepoOperationState{shared.RepoOperationStateAm}
)

// familyOf is the family of an operation state.
func familyOf(state shared.RepoOperationState) []shared.RepoOperationState {
	switch state {
	case shared.RepoOperationStateMerge:
		return mergeFamily
	case shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive:
		return rebaseFamily
	case shared.RepoOperationStateCherryPick:
		return cherryPickFamily
	case shared.RepoOperationStateRevert:
		return revertFamily
	case shared.RepoOperationStateAm:
		return amFamily
	}
	return []shared.RepoOperationState{state}
}

// operationLabel names an operation in messages.
func operationLabel(state shared.RepoOperationState) string {
	switch state {
	case shared.RepoOperationStateNone:
		return "operation"
	case shared.RepoOperationStateRebaseInteractive:
		return "rebase"
	case shared.RepoOperationStateAm:
		return "patch application"
	}
	return string(state)
}

// RepoKey is a short, stable key of a repository's path, for the names of its scratch files.
func RepoKey(dir string) string {
	sum := sha1.Sum([]byte(dir))
	return hex.EncodeToString(sum[:])[:12]
}

// TmpDir is the backend's private scratch folder (todo lists, messages…). A paused interactive rebase names
// files in it, so its name never changes; the user id keeps the users of a shared temporary folder apart.
func (b *Backend) TmpDir() string {
	if uid := os.Getuid(); uid >= 0 {
		return filepath.Join(os.TempDir(), "adar-"+strconv.Itoa(uid))
	}
	return filepath.Join(os.TempDir(), "adar")
}

// ensureTmpDir makes TmpDir, owner-only, and returns it.
func (b *Backend) ensureTmpDir() (string, error) {
	dir := b.TmpDir()
	return dir, system.EnsurePrivateDir(dir)
}

// cleanupRebaseFiles removes the message files of finished interactive rebases of repo (a stopped rebase still
// names them in its exec lines), and the interactive rebase marker once no rebase is in progress.
func (b *Backend) cleanupRebaseFiles(repo string) {
	state := b.repoState(repo)
	if state != shared.RepoOperationStateRebase && state != shared.RepoOperationStateRebaseInteractive {
		b.clearInteractiveRebaseMarker(repo)
	}
	if state != shared.RepoOperationStateNone {
		return
	}
	entries, err := os.ReadDir(b.TmpDir())
	if err != nil {
		return // no scratch folder: nothing to clean
	}
	prefix := "rebase-" + RepoKey(repo) + "-"
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			os.RemoveAll(filepath.Join(b.TmpDir(), e.Name())) // best effort, as the scratch folder is
		}
	}
}

// fileExists reports whether p is there.
func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// describeCommit is a commit's short sha and subject ("abc1234 Fix the thing"), "" when rev is none.
func (b *Backend) describeCommit(repo, rev string) string {
	r, err := b.git(repo, []string{"log", "-1", "--no-show-signature", "--format=%h %s", rev, "--"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// isUnborn reports whether HEAD has no commit yet.
func (b *Backend) isUnborn(repo string) bool {
	r, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", "HEAD"}, gitrun.RunOptions{AllowFailure: true})
	return err != nil || r.Code != 0
}

// hasStagedChanges reports whether the index differs from HEAD.
func (b *Backend) hasStagedChanges(repo string) bool {
	if b.isUnborn(repo) {
		r, err := b.git(repo, []string{"ls-files", "--cached", "-z"}, gitrun.RunOptions{AllowFailure: true})
		return err == nil && r.Stdout != ""
	}
	r, err := b.git(repo, []string{"diff", "--cached", "--quiet"}, gitrun.RunOptions{OKCodes: []int{0, 1}})
	return err == nil && r.Code == 1
}

// gitAtLeast reports whether git is at least major.minor.
func (b *Backend) gitAtLeast(major, minor int) bool {
	parts := strings.SplitN(b.gitVersionString(), ".", 3)
	if len(parts) < 2 {
		return false
	}
	a, _ := strconv.Atoi(parts[0])
	c, _ := strconv.Atoi(strings.TrimFunc(parts[1], func(r rune) bool { return r < '0' || r > '9' }))
	return a > major || a == major && c >= minor
}

// runOperation runs a command that can stop on conflicts, and says how it ended.
func (b *Backend) runOperation(repo string, args []string, family []shared.RepoOperationState, opts gitrun.RunOptions) (shared.OperationResult, error) {
	opts.AllowFailure = true
	r, err := b.git(repo, args, opts)
	if err != nil {
		return shared.OperationResult{}, err
	}
	return b.finishOperation(repo, args, r, family)
}

var (
	emptyPickRe     = regexp.MustCompile(`(?i)previous cherry-pick is now empty`)
	nothingToCommit = regexp.MustCompile(`(?i)nothing to commit|no changes - did you forget|nothing added to commit|is now empty`)
)

// suggestSkip adds a hint to a result stopped because the current commit has nothing left to commit.
func suggestSkip(res shared.OperationResult, output string) shared.OperationResult {
	if res.OK || len(res.Conflicts) > 0 || !nothingToCommit.MatchString(output) {
		return res
	}
	res.Message = "Nothing left to commit for the current commit: its changes are already present. Use Skip to drop it.\n" + res.Message
	return res
}

// Merge merges ref into the checked-out branch: fast-forward when it can (unless NoFF), squashed without a commit
// with Squash.
func (b *Backend) Merge(repo, ref string, opts shared.MergeOptions) (shared.OperationResult, error) {
	r, err := Arg(ref, "ref")
	if err != nil {
		return shared.OperationResult{}, err
	}
	modes := 0
	for _, on := range []bool{opts.NoFF, opts.FFOnly, opts.Squash} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		return shared.OperationResult{}, invalidArgument("Choose only one of no-ff, ff-only and squash")
	}
	args := []string{"merge", "--no-edit"}
	switch {
	case opts.NoFF:
		args = append(args, "--no-ff")
	case opts.FFOnly:
		args = append(args, "--ff-only")
	case opts.Squash:
		args = append(args, "--squash")
	}
	if !opts.Squash && strings.TrimSpace(opts.Message) != "" {
		args = append(args, "-m", opts.Message)
	}
	args = append(args, r)
	var out shared.OperationResult
	err = exclusive(repo, func() (err error) {
		out, err = b.runOperation(repo, args, mergeFamily, gitrun.RunOptions{})
		return err
	})
	return out, err
}

// Rebase rebases the checked-out branch onto another, stashing local changes around it.
func (b *Backend) Rebase(repo, onto string) (shared.OperationResult, error) {
	o, err := Arg(onto, "branch")
	if err != nil {
		return shared.OperationResult{}, err
	}
	var out shared.OperationResult
	err = exclusive(repo, func() (err error) {
		b.clearInteractiveRebaseMarker(repo)
		out, err = b.runOperation(repo, []string{"rebase", "--autostash", o}, rebaseFamily, gitrun.RunOptions{})
		return err
	})
	return out, err
}

// oldestFirst are the full shas of revs, oldest first whatever order they were chosen in. The date order is
// ambiguous for commits made in the same second, so the topological order of the history between the commits and
// their common ancestor is used when there is one.
func (b *Backend) oldestFirst(repo string, revs []string) ([]string, error) {
	sorted, err := b.git(repo, append(append([]string{"rev-list", "--no-walk=sorted", "--reverse"}, revs...), "--"), gitrun.RunOptions{})
	if err != nil {
		return nil, err
	}
	var byDate []string
	for _, l := range strings.Split(sorted.Stdout, "\n") {
		if l = strings.TrimSpace(l); l != "" && !slices.Contains(byDate, l) {
			byDate = append(byDate, l)
		}
	}
	if len(byDate) < 2 {
		return byDate, nil
	}
	mb, err := b.git(repo, append([]string{"merge-base", "--octopus"}, byDate...), gitrun.RunOptions{AllowFailure: true})
	if err != nil || mb.Code != 0 {
		return byDate, nil
	}
	bases := strings.Fields(mb.Stdout)
	if len(bases) == 0 {
		return byDate, nil
	}
	args := append([]string{"rev-list", "--topo-order", "--reverse"}, byDate...)
	for _, base := range bases {
		args = append(args, "^"+base)
	}
	walk, err := b.git(repo, append(args, "--"), gitrun.RunOptions{AllowFailure: true})
	if err != nil || walk.Code != 0 {
		return byDate, nil
	}
	// A chosen commit that is the common ancestor of the others is left out by ^base: it goes first.
	var topo []string
	add := func(s string) {
		if slices.Contains(byDate, s) && !slices.Contains(topo, s) {
			topo = append(topo, s)
		}
	}
	for _, base := range bases {
		add(base)
	}
	for _, l := range strings.Split(walk.Stdout, "\n") {
		add(strings.TrimSpace(l))
	}
	if len(topo) != len(byDate) {
		return byDate, nil
	}
	return topo, nil
}

// CherryPick applies commits on the checked-out branch, oldest first; commits whose changes are there already are
// skipped, and merge commits are applied against their first parent.
func (b *Backend) CherryPick(repo string, shas []string, opts shared.CherryPickOptions) (shared.OperationResult, error) {
	if len(shas) == 0 {
		return shared.OperationResult{}, invalidArgument("No commits to cherry-pick")
	}
	list := make([]string, 0, len(shas))
	for _, s := range shas {
		v, err := Arg(s, "commit")
		if err != nil {
			return shared.OperationResult{}, err
		}
		list = append(list, v)
	}
	var out shared.OperationResult
	err := exclusive(repo, func() error {
		ordered, err := b.oldestFirst(repo, list)
		if err != nil {
			return err
		}
		if len(ordered) == 0 {
			return invalidArgument("No commits to cherry-pick")
		}
		parents, err := b.git(repo, append(append([]string{"rev-list", "--no-walk", "--parents"}, ordered...), "--"), gitrun.RunOptions{})
		if err != nil {
			return err
		}
		hasMerge := slices.ContainsFunc(strings.Split(parents.Stdout, "\n"), func(l string) bool { return len(strings.Fields(l)) > 2 })
		args := []string{"cherry-pick"}
		if opts.NoCommit {
			args = append(args, "--no-commit")
		}
		if hasMerge {
			args = append(args, "-m", "1")
		}
		args = append(args, ordered...)
		r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
		if err != nil {
			return err
		}
		// Commits whose changes are already present: skipped instead of stopping.
		var skipped []string
		for i := 0; i < len(ordered) && r.Code != 0 && emptyPickRe.MatchString(combinedOutput(r)); i++ {
			if len(b.conflictedPaths(repo)) > 0 {
				break
			}
			what := b.describeCommit(repo, "CHERRY_PICK_HEAD")
			if what == "" {
				what = "a commit"
			}
			skipped = append(skipped, what)
			if r, err = b.git(repo, []string{"cherry-pick", "--skip"}, gitrun.RunOptions{AllowFailure: true}); err != nil {
				return err
			}
		}
		var extra string
		if len(skipped) > 0 {
			s := "s"
			if len(skipped) == 1 {
				s = ""
			}
			extra = fmt.Sprintf("Skipped %d commit%s whose changes are already present: %s", len(skipped), s, strings.Join(skipped, "; "))
		}
		out, err = b.finishOperation(repo, args, r, cherryPickFamily, extra)
		return err
	})
	return out, err
}

// Revert makes a commit undoing another; a merge commit is reverted against its parent Mainline.
func (b *Backend) Revert(repo, sha string, opts shared.RevertOptions) (shared.OperationResult, error) {
	s, err := Arg(sha, "commit")
	if err != nil {
		return shared.OperationResult{}, err
	}
	if opts.Mainline != nil && *opts.Mainline < 1 {
		return shared.OperationResult{}, invalidArgument("Invalid mainline parent number")
	}
	args := []string{"revert", "--no-edit"}
	if opts.NoCommit {
		args = append(args, "--no-commit")
	}
	if opts.Mainline != nil {
		args = append(args, "-m", strconv.Itoa(*opts.Mainline))
	}
	args = append(args, s)
	var out shared.OperationResult
	err = exclusive(repo, func() (err error) {
		out, err = b.runOperation(repo, args, revertFamily, gitrun.RunOptions{})
		return err
	})
	return out, err
}

// continueRebase continues a rebase, with a new message for the commit it stopped at when given one.
func (b *Backend) continueRebase(repo, message string) (shared.OperationResult, error) {
	dir, err := b.gitDir(repo)
	if err != nil {
		return shared.OperationResult{}, err
	}
	mergeDir := filepath.Join(dir, "rebase-merge")
	var pre []string
	if message != "" {
		switch {
		case isDir(mergeDir) && fileExists(filepath.Join(mergeDir, "amend")):
			// Stopped at an edit: amend HEAD with what is staged and the new message.
			args := []string{"commit", "--amend", "-F", "-", "--cleanup=whitespace", "--allow-empty"}
			r, err := b.git(repo, args, gitrun.RunOptions{Input: []byte(message), AllowFailure: true})
			if err != nil {
				return shared.OperationResult{}, err
			}
			if r.Code != 0 {
				return b.finishOperation(repo, args, r, rebaseFamily)
			}
		case isDir(mergeDir):
			// Stopped on conflicts: git commits the resolution with rebase-merge/message and the original author.
			// The scissors cleanup keeps lines starting with '#' and drops the template below the scissors.
			if !strings.HasSuffix(message, "\n") {
				message += "\n"
			}
			if err := os.WriteFile(filepath.Join(mergeDir, "message"), []byte(message), 0o644); err != nil {
				return shared.OperationResult{}, err
			}
			pre = []string{"-c", "commit.cleanup=scissors"}
		case b.hasStagedChanges(repo):
			args := []string{"commit", "-F", "-", "--cleanup=whitespace"}
			r, err := b.git(repo, args, gitrun.RunOptions{Input: []byte(message), AllowFailure: true})
			if err != nil {
				return shared.OperationResult{}, err
			}
			if r.Code != 0 {
				return b.finishOperation(repo, args, r, rebaseFamily)
			}
		}
	}
	args := append(pre, "rebase", "--continue")
	r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.OperationResult{}, err
	}
	res, err := b.finishOperation(repo, args, r, rebaseFamily)
	return suggestSkip(res, combinedOutput(r)), err
}

// continueSequencer continues a cherry-pick or a revert, committing the resolution with message when given one.
func (b *Backend) continueSequencer(repo, cmd, message string) (shared.OperationResult, error) {
	family := cherryPickFamily
	if cmd == "revert" {
		family = revertFamily
	}
	if message != "" {
		// The authorship comes from CHERRY_PICK_HEAD.
		r, err := b.git(repo, []string{"commit", "-F", "-", "--cleanup=whitespace"}, gitrun.RunOptions{Input: []byte(message), AllowFailure: true})
		if err != nil {
			return shared.OperationResult{}, err
		}
		if r.Code != 0 {
			res, err := b.finishOperation(repo, []string{"commit", "-F", "-"}, r, family)
			return suggestSkip(res, combinedOutput(r)), err
		}
		// A single pick is complete once committed; a sequence goes on with the next commit.
		if state := b.repoState(repo); !slices.Contains(family, state) {
			return shared.OperationResult{OK: true, Conflicts: []string{}, Message: combinedOutput(r), State: state}, nil
		}
	}
	args := []string{cmd, "--continue"}
	r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return shared.OperationResult{}, err
	}
	res, err := b.finishOperation(repo, args, r, family)
	return suggestSkip(res, combinedOutput(r)), err
}

// ContinueOperation goes on with the operation in progress once its conflicts are resolved; message replaces the
// message of the commit it makes.
func (b *Backend) ContinueOperation(repo string, opts shared.ContinueOptions) (shared.OperationResult, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.OperationResult{}, err
	}
	message := ""
	if strings.TrimSpace(opts.Message) != "" {
		message = opts.Message
	}
	var out shared.OperationResult
	err := exclusive(repo, func() error {
		state := b.repoState(repo)
		switch state {
		case shared.RepoOperationStateNone:
			return invalidArgument("There is no operation in progress")
		case shared.RepoOperationStateBisect:
			return invalidArgument("A bisect has no continue step")
		}
		if conflicts := b.conflictedPaths(repo); len(conflicts) > 0 {
			s := "s"
			if len(conflicts) == 1 {
				s = ""
			}
			out = shared.OperationResult{Conflicts: conflicts, State: state, Message: fmt.Sprintf("Resolve %d conflicted file%s before continuing the %s.", len(conflicts), s, operationLabel(state))}
			return nil
		}
		var err error
		switch state {
		case shared.RepoOperationStateMerge:
			// MERGE_MSG lists the conflicted files as '#' comments: stripped.
			args := []string{"commit", "--no-edit", "--cleanup=strip"}
			var input []byte
			if message != "" {
				args, input = []string{"commit", "-F", "-", "--cleanup=whitespace"}, []byte(message)
			}
			var r gitrun.Result
			if r, err = b.git(repo, args, gitrun.RunOptions{Input: input, AllowFailure: true}); err == nil {
				out, err = b.finishOperation(repo, args, r, mergeFamily)
			}
		case shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive:
			out, err = b.continueRebase(repo, message)
		case shared.RepoOperationStateCherryPick:
			out, err = b.continueSequencer(repo, "cherry-pick", message)
		case shared.RepoOperationStateRevert:
			out, err = b.continueSequencer(repo, "revert", message)
		case shared.RepoOperationStateAm:
			out, err = b.runOperation(repo, []string{"am", "--continue"}, amFamily, gitrun.RunOptions{})
		}
		b.cleanupRebaseFiles(repo)
		return err
	})
	return out, err
}

// AbortOperation puts the repository back as it was before the operation in progress.
func (b *Backend) AbortOperation(repo string) error {
	if _, err := b.assertRepo(repo); err != nil {
		return err
	}
	return exclusive(repo, func() error {
		var args []string
		switch state := b.repoState(repo); state {
		case shared.RepoOperationStateNone:
			return invalidArgument("There is no operation in progress")
		case shared.RepoOperationStateRebaseInteractive:
			args = []string{"rebase", "--abort"}
		case shared.RepoOperationStateBisect:
			args = []string{"bisect", "reset"}
		default:
			args = []string{string(state), "--abort"}
		}
		r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true})
		b.cleanupRebaseFiles(repo)
		if err != nil {
			return err
		}
		if r.Code != 0 {
			return gitrun.GitError(gitrun.CommandDisplay(args), r)
		}
		return nil
	})
}

// SkipOperation drops the commit a rebase, cherry-pick, revert or patch application stopped at, and goes on.
func (b *Backend) SkipOperation(repo string) (shared.OperationResult, error) {
	if _, err := b.assertRepo(repo); err != nil {
		return shared.OperationResult{}, err
	}
	var out shared.OperationResult
	err := exclusive(repo, func() error {
		state := b.repoState(repo)
		var args []string
		switch state {
		case shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive:
			args = []string{"rebase", "--skip"}
		case shared.RepoOperationStateCherryPick, shared.RepoOperationStateRevert, shared.RepoOperationStateAm:
			args = []string{string(state), "--skip"}
		case shared.RepoOperationStateNone:
			return invalidArgument("There is no operation in progress")
		default:
			return invalidArgument(fmt.Sprintf("A %s cannot skip commits", operationLabel(state)))
		}
		var err error
		out, err = b.runOperation(repo, args, familyOf(state), gitrun.RunOptions{})
		b.cleanupRebaseFiles(repo)
		return err
	})
	return out, err
}

// rebaseRange is the range of an interactive rebase from base ("ROOT": every commit of HEAD).
func (b *Backend) rebaseRange(repo, base string) (string, error) {
	if base == "ROOT" {
		return "HEAD", nil
	}
	v, err := Arg(base, "base")
	if err != nil {
		return "", err
	}
	if _, err := b.resolveCommit(repo, v); err != nil {
		return "", err
	}
	return v + "..HEAD", nil
}

// RebaseCommits lists the commits an interactive rebase from base rewrites, oldest first, merges left out.
func (b *Backend) RebaseCommits(repo, base string) ([]shared.Commit, error) {
	if b.isUnborn(repo) {
		return []shared.Commit{}, nil
	}
	rng, err := b.rebaseRange(repo, base)
	if err != nil {
		return nil, err
	}
	r, err := b.git(repo, []string{"log", "--no-show-signature", "--reverse", "--topo-order", "--no-merges", "-z", "--format=" + WriteLogFormat, rng, "--"}, gitrun.RunOptions{})
	if err != nil {
		return nil, err
	}
	commits := ParseWriteLog(r.Stdout)
	if commits == nil {
		commits = []shared.Commit{}
	}
	return commits, nil
}

// RebaseMergeCount counts the merge commits in the range of an interactive rebase from base: the todo lists only
// the other commits, so these would be flattened and the changes made in them lost.
func (b *Backend) RebaseMergeCount(repo, base string) (int, error) {
	if b.isUnborn(repo) {
		return 0, nil
	}
	rng, err := b.rebaseRange(repo, base)
	if err != nil {
		return 0, err
	}
	r, err := b.git(repo, []string{"rev-list", "--merges", "--count", rng, "--"}, gitrun.RunOptions{})
	if err != nil {
		return 0, err
	}
	n, _ := strconv.Atoi(strings.TrimSpace(r.Stdout)) // 0 when git printed no count
	return n, nil
}

// shellPath is a path as written in the sh command lines git runs (forward slashes on Windows).
func shellPath(p string) string {
	if runtime.GOOS == "windows" {
		return filepath.ToSlash(p)
	}
	return p
}

// InteractiveRebase rewrites the commits from base as todo says (oldest first, every commit once), running
// git rebase -i with the todo written for it and the new messages amended by exec lines, so that no editor opens.
func (b *Backend) InteractiveRebase(repo, base string, todo []shared.RebaseTodoItem, opts shared.InteractiveRebaseOptions) (shared.OperationResult, error) {
	isRoot := base == "ROOT"
	if !isRoot {
		if _, err := Arg(base, "base"); err != nil {
			return shared.OperationResult{}, err
		}
	}
	var out shared.OperationResult
	err := exclusive(repo, func() error {
		if before := b.repoState(repo); before != shared.RepoOperationStateNone {
			return invalidArgument(fmt.Sprintf("Cannot start an interactive rebase while a %s is in progress", before))
		}
		// Counted under the lock: the range may have gained merges since the window asked.
		merges, err := b.RebaseMergeCount(repo, base)
		if err != nil {
			return err
		}
		if merges > 0 && !opts.FlattenMerges {
			what, them := fmt.Sprintf("%d merge commits", merges), "them"
			if merges == 1 {
				what, them = "a merge commit", "it"
			}
			return invalidArgument(fmt.Sprintf("This range contains %s: an interactive rebase would flatten %s into a linear history and drop any changes made in the merge itself. Confirm flattening to continue.", what, them))
		}
		commits, err := b.RebaseCommits(repo, base)
		if err != nil {
			return err
		}
		if len(commits) == 0 {
			return invalidArgument("There are no commits to rebase")
		}
		items, err := ResolveTodo(todo, commits)
		if err != nil {
			return err
		}
		full := map[string]string{}
		for _, sha := range MessagesNeeded(items) {
			// Messages are read and written as UTF-8, whatever i18n.commitEncoding says.
			r, err := b.git(repo, []string{"log", "-1", "--no-show-signature", "--encoding=UTF-8", "--format=%B", sha, "--"}, gitrun.RunOptions{})
			if err != nil {
				return err
			}
			full[sha] = r.Stdout
		}
		steps := BuildTodo(items, full)

		tmp, err := b.ensureTmpDir()
		if err != nil {
			return err
		}
		dir, err := os.MkdirTemp(tmp, "rebase-"+RepoKey(repo)+"-")
		if err != nil {
			return err
		}
		todoFile := filepath.Join(dir, "git-rebase-todo")
		var lines []string
		n := 0
		for _, step := range steps {
			if step.Kind == "line" {
				lines = append(lines, step.Text)
				continue
			}
			n++
			msgFile := filepath.Join(dir, fmt.Sprintf("message-%d.txt", n))
			if err := os.WriteFile(msgFile, []byte(step.Message), 0o600); err != nil {
				return err
			}
			lines = append(lines, "exec git -c i18n.commitEncoding=UTF-8 commit --amend --only --allow-empty --no-verify --cleanup=whitespace -F "+ShellQuote(shellPath(msgFile)))
		}
		if err := os.WriteFile(todoFile, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			return err
		}
		args := []string{"rebase", "-i", "--autostash", "--no-autosquash", "--no-rebase-merges"}
		if b.gitAtLeast(2, 38) {
			args = append(args, "--no-update-refs")
		}
		// A failed message amend (signing, identity) runs again on Continue instead of being dropped.
		if b.gitAtLeast(2, 22) {
			args = append(args, "--reschedule-failed-exec")
		}
		if isRoot {
			args = append(args, "--root")
		} else {
			args = append(args, base)
		}
		// Written before git makes rebase-merge; cleanupRebaseFiles removes it once the rebase is over. Without it
		// a paused rebase is merely reported as a plain one.
		if gitDir, err := b.gitDir(repo); err == nil {
			os.WriteFile(filepath.Join(gitDir, interactiveRebaseMarker), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
		}
		r, err := b.git(repo, args, gitrun.RunOptions{AllowFailure: true, Env: map[string]string{
			"GIT_SEQUENCE_EDITOR": "cp " + ShellQuote(shellPath(todoFile)),
			"GIT_EDITOR":          "true",
		}})
		if err == nil {
			out, err = b.finishOperation(repo, args, r, rebaseFamily)
		}
		os.Remove(todoFile) // the message files stay while the rebase is paused
		b.cleanupRebaseFiles(repo)
		if err != nil {
			return err
		}
		if !out.OK && len(out.Conflicts) == 0 {
			intro := "Rebase paused. Make your changes, then Continue."
			if at := b.describeCommit(repo, "HEAD"); at != "" {
				intro = "Rebase paused at " + at + ". Make your changes, then Continue."
			}
			out.Message = strings.TrimSpace(intro + "\n" + out.Message)
		}
		return nil
	})
	return out, err
}
