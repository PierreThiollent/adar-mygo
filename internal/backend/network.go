package backend

// Fetch, pull and push (src/main/git/write/remotes.ts), and what an operation that can stop on conflicts
// leaves (write/util.ts).

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/internal/git"
	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/PierreThiollent/adar-mygo/internal/system"
)

// The repository states an operation can leave, by operation.
var (
	pullFamily = []shared.RepoOperationState{shared.RepoOperationStateMerge, shared.RepoOperationStateRebase, shared.RepoOperationStateRebaseInteractive}
)

// gitNetwork runs a command that talks to a remote: without a timeout and without a terminal to ask a password
// on, but with the askpass helper, which asks the window; it reports git's progress as events of opID (when set).
// A command whose credential prompt the user dismissed fails with CodeCancelled, even with opts.AllowFailure.
func (b *Backend) gitNetwork(repo string, args []string, opID string, opts gitrun.RunOptions) (gitrun.Result, error) {
	return b.gitNetworkIn(repo, repo, args, opID, opts)
}

// gitNetworkIn is gitNetwork run in dir, its progress reported as repo's: "" for a clone, which has none yet.
func (b *Backend) gitNetworkIn(dir, repo string, args []string, opID string, opts gitrun.RunOptions) (gitrun.Result, error) {
	if opts.Timeout == 0 {
		opts.Timeout = -1
	}
	env := map[string]string{"GIT_TERMINAL_PROMPT": "0"}
	for k, v := range b.askpassEnv {
		env[k] = v
	}
	op := randomID()
	if b.askpass != nil {
		env[system.AskpassOpEnv] = op
		defer b.askpass.TakeCancelled(op)
	}
	for k, v := range opts.Env {
		env[k] = v
	}
	opts.Env = env
	if opID != "" && b.opts.Emit != nil {
		opts.OnProgress = func(line string) {
			ev := shared.AdarEvent{Type: shared.EventProgress, OpID: opID, RepoPath: repo, Message: line}
			if p, ok := gitrun.ParseProgressPercent(line); ok {
				f := float64(p)
				ev.Percent = &f
			}
			b.opts.Emit(ev)
		}
		defer b.opts.Emit(shared.AdarEvent{Type: shared.EventProgress, OpID: opID, RepoPath: repo, Done: true})
	}
	r, err := b.git(dir, args, opts)
	if b.askpass != nil && (r.Code != 0 || err != nil) && codeOf(err) != shared.CodeCancelled && b.askpass.TakeCancelled(op) {
		return r, &shared.AdarError{AdarErrorPayload: shared.AdarErrorPayload{Message: "Authentication cancelled", Code: shared.CodeCancelled, Command: gitrun.CommandDisplay(args)}}
	}
	return r, err
}

// randomID is a random hex id.
func randomID() string {
	b := make([]byte, 16)
	rand.Read(b) // crypto/rand.Read never fails
	return hex.EncodeToString(b)
}

// branchUpstream is the remote and branch (refs/heads/x) a branch tracks; ok is false when it tracks none.
func (b *Backend) branchUpstream(repo, branch string) (remote, merge string, ok bool) {
	get := func(key string) string {
		r, err := b.git(repo, []string{"config", "--get", key}, gitrun.RunOptions{AllowFailure: true})
		if err != nil || r.Code != 0 {
			return ""
		}
		return strings.TrimSpace(r.Stdout)
	}
	remote, merge = get("branch."+branch+".remote"), get("branch."+branch+".merge")
	return remote, merge, remote != "" && merge != ""
}

// conflictedPaths are the paths with unmerged index entries.
func (b *Backend) conflictedPaths(repo string) []string {
	// Not git diff --diff-filter=U: porcelain diff rewrites the index.
	r, err := b.git(repo, []string{"ls-files", "-u", "-z"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return nil
	}
	var out []string
	for rec := range strings.SplitSeq(r.Stdout, "\x00") {
		if _, p, ok := strings.Cut(rec, "\t"); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// repoState is the operation repo is in the middle of.
func (b *Backend) repoState(repo string) shared.RepoOperationState {
	dir, err := b.gitDir(repo)
	if err != nil {
		return shared.RepoOperationStateNone
	}
	return operationState(dir)
}

// combinedOutput is git's output and errors, for a toast.
func combinedOutput(r gitrun.Result) string {
	var parts []string
	for _, p := range []string{strings.TrimSpace(r.Stdout), strings.TrimSpace(r.Stderr)} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "\n")
}

// finishOperation reads what a command that can stop on conflicts left: done, stopped on conflicts or still in
// progress (one of family), or failed. extra, when given, goes before git's output in the message.
func (b *Backend) finishOperation(repo string, args []string, r gitrun.Result, family []shared.RepoOperationState, extra ...string) (shared.OperationResult, error) {
	// git am reports a patch that does not apply with exit 128, but stays in progress.
	if r.Code >= 128 && !(slices.Contains(family, shared.RepoOperationStateAm) && b.repoState(repo) == shared.RepoOperationStateAm) {
		return shared.OperationResult{}, reclassifyDirty(gitrun.GitError(gitrun.CommandDisplay(args), r))
	}
	conflicts, state := b.conflictedPaths(repo), b.repoState(repo)
	if conflicts == nil {
		conflicts = []string{}
	}
	var parts []string
	for _, p := range append(extra, combinedOutput(r)) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	out := shared.OperationResult{Conflicts: conflicts, Message: strings.Join(parts, "\n"), State: state}
	inProgress := slices.Contains(family, state)
	switch {
	case r.Code == 0:
		out.OK = !inProgress && len(conflicts) == 0
		return out, nil
	case len(conflicts) > 0 || inProgress:
		return out, nil
	}
	return shared.OperationResult{}, reclassifyDirty(gitrun.GitError(gitrun.CommandDisplay(args), r))
}

// Fetch fetches a remote, every one with opts.All, or the default ones; a repository without remotes has
// nothing to fetch.
func (b *Backend) Fetch(repo string, opts shared.FetchOptions) error {
	args := []string{"fetch", "--progress"}
	if opts.Prune {
		args = append(args, "--prune")
	}
	switch {
	case opts.All:
		args = append(args, "--all")
	case opts.Remote != "":
		r, err := Arg(opts.Remote, "remote")
		if err != nil {
			return err
		}
		args = append(args, r)
	default:
		if remotes, err := b.listRemotes(repo); err != nil || len(remotes) == 0 {
			return err
		}
	}
	// Not exclusive: a fetch only moves remote-tracking refs, and must not hold local work back.
	_, err := b.gitNetwork(repo, args, opts.OpID, gitrun.RunOptions{})
	return err
}

var divergedRe = regexp.MustCompile(`(?i)not possible to fast-forward|diverg`)

// Pull pulls the checked-out branch from its upstream: fast-forward only (the default), merging or rebasing.
func (b *Backend) Pull(repo string, opts shared.PullOptions) (shared.OperationResult, error) {
	mode := opts.Mode
	if mode == "" {
		mode = shared.PullFFOnly
	}
	if !slices.Contains([]shared.PullMode{shared.PullFFOnly, shared.PullMerge, shared.PullRebase}, mode) {
		return shared.OperationResult{}, invalidArgument("Invalid pull mode: " + string(mode))
	}
	var out shared.OperationResult
	err := exclusive(repo, func() error {
		branch := b.currentBranch(repo)
		if branch == "" {
			return invalidArgument("Cannot pull: HEAD is detached")
		}
		if _, _, ok := b.branchUpstream(repo, branch); !ok {
			return invalidArgument(branch + " has no upstream")
		}
		args := []string{"pull", "--progress"}
		switch mode {
		case shared.PullFFOnly:
			args = append(args, "--ff-only")
		case shared.PullMerge:
			args = append(args, "--no-rebase", "--ff", "--no-edit")
		default:
			args = append(args, "--rebase", "--autostash")
			b.clearInteractiveRebaseMarker(repo)
		}
		r, err := b.gitNetwork(repo, args, opts.OpID, gitrun.RunOptions{AllowFailure: true})
		if err != nil {
			return err
		}
		if r.Code != 0 && mode == shared.PullFFOnly && divergedRe.MatchString(r.Stderr) {
			// git's own "fatal: Not possible to fast-forward" and its hints would only repeat this.
			out = shared.OperationResult{Conflicts: []string{}, Message: "Not possible to fast-forward: " + branch + " and its upstream have diverged.", State: b.repoState(repo)}
			return nil
		}
		out, err = b.finishOperation(repo, args, r, pullFamily)
		return err
	})
	return out, err
}

// clearInteractiveRebaseMarker forgets that a rebase was interactive once no rebase is in progress.
func (b *Backend) clearInteractiveRebaseMarker(repo string) {
	dir, err := b.gitDir(repo)
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "rebase-merge")); err == nil {
		return
	}
	// Best effort: nothing to clean when it is gone already.
	_ = os.Remove(filepath.Join(dir, interactiveRebaseMarker))
}

var staleLease = regexp.MustCompile(`(?i)stale info|remote ref updated since checkout`)

// leaseRefused is the refusal of a force push that would drop commits pushed by someone else.
func leaseRefused(remote, remoteBranch, branch string, cause error) error {
	message := "Force push refused: " + remote + "/" + remoteBranch + " has commits your local " + branch + " has never contained (someone else pushed). Pull or review them first."
	var e *shared.AdarError
	if errors.As(cause, &e) {
		c := *e
		c.Message = message
		return &c
	}
	return &shared.AdarError{Code: shared.CodeGitFailed, Message: message}
}

// branchHasContained says whether sha is reachable from the branch's tip or a commit its reflog recorded.
func (b *Backend) branchHasContained(repo, branch, sha string) bool {
	ref := "refs/heads/" + branch
	tips := []string{ref}
	if r, err := b.git(repo, []string{"log", "-g", "--no-show-signature", "--format=%H", ref, "--"}, gitrun.RunOptions{AllowFailure: true}); err == nil && r.Code == 0 {
		for l := range strings.SplitSeq(r.Stdout, "\n") {
			if shaRe.MatchString(l) {
				tips = append(tips, l)
			}
		}
	}
	// --not does not apply to --stdin, hence the ^ on every line.
	var input strings.Builder
	for _, t := range tips {
		input.WriteString("^" + t + "\n")
	}
	r, err := b.git(repo, []string{"rev-list", "--count", sha, "--stdin"}, gitrun.RunOptions{Input: []byte(input.String())})
	return err == nil && strings.TrimSpace(r.Stdout) == "0"
}

var shaRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// Push pushes a branch (the checked-out one by default) to its upstream, or to opts' remote and branch.
// A force push "with lease" refuses to drop commits it never saw.
func (b *Backend) Push(repo string, opts shared.PushOptions) error {
	force := opts.Force
	if !slices.Contains([]shared.ForcePushMode{shared.ForcePushOff, shared.ForcePushWithLease, shared.ForcePushForce}, force) {
		return invalidArgument("Invalid force mode: " + string(force))
	}
	branch := b.currentBranch(repo)
	if opts.Branch != "" {
		var err error
		if branch, err = NameArg(opts.Branch, "branch name"); err != nil {
			return err
		}
	}
	if branch == "" {
		return invalidArgument("Cannot push: HEAD is detached")
	}
	if !b.refExists(repo, "refs/heads/"+branch) {
		return notFound("Branch "+branch+" has no commits to push", "")
	}
	remotes, err := b.listRemotes(repo)
	if err != nil {
		return err
	}
	upRemote, upMerge, hasUpstream := b.branchUpstream(repo, branch)
	if !slices.Contains(remotes, upRemote) {
		hasUpstream = false
	}
	remote := opts.Remote
	switch {
	case remote != "":
		if remote, err = Arg(remote, "remote"); err != nil {
			return err
		}
	case hasUpstream:
		remote = upRemote
	case slices.Contains(remotes, "origin"):
		remote = "origin"
	case len(remotes) > 0:
		remote = remotes[0]
	default:
		return invalidArgument("This repository has no remotes")
	}
	remoteBranch := branch
	switch {
	case opts.RemoteBranch != "":
		if remoteBranch, err = NameArg(opts.RemoteBranch, "remote branch name"); err != nil {
			return err
		}
	case hasUpstream && remote == upRemote && strings.HasPrefix(upMerge, "refs/heads/"):
		remoteBranch = strings.TrimPrefix(upMerge, "refs/heads/")
	}
	remoteBranch = strings.TrimPrefix(remoteBranch, "refs/heads/")
	// A bare --force-with-lease checks the remote against the remote-tracking ref, which a background fetch
	// moves to someone else's commits: push.useForceIfIncludes also asks that the branch once held that tip. It
	// reads the tracking ref's reflog, which a fresh clone lacks: then this checks it, and leases explicitly.
	lease := "--force-with-lease"
	if force == shared.ForcePushWithLease {
		tracking := "refs/remotes/" + remote + "/" + remoteBranch
		if expected, err := b.resolveCommit(repo, tracking); err == nil {
			last, _ := b.git(repo, []string{"log", "-g", "-1", "--no-show-signature", "--format=%H", tracking, "--"}, gitrun.RunOptions{AllowFailure: true})
			if last.Code != 0 || strings.TrimSpace(last.Stdout) == "" {
				if !b.branchHasContained(repo, branch, expected) {
					return leaseRefused(remote, remoteBranch, branch, nil)
				}
				lease = "--force-with-lease=refs/heads/" + remoteBranch + ":" + expected
			}
		}
	}
	args := []string{"push", "--progress"}
	if force == shared.ForcePushWithLease {
		args = []string{"-c", "push.useForceIfIncludes=true", "push", "--progress"}
	}
	if opts.SetUpstream {
		args = append(args, "--set-upstream")
	}
	switch force {
	case shared.ForcePushWithLease:
		args = append(args, lease)
	case shared.ForcePushForce:
		args = append(args, "--force")
	}
	if opts.Tags {
		args = append(args, "--follow-tags")
	}
	args = append(args, remote, "refs/heads/"+branch+":refs/heads/"+remoteBranch)
	_, err = b.gitNetwork(repo, args, opts.OpID, gitrun.RunOptions{})
	if err != nil && force == shared.ForcePushWithLease && staleLease.MatchString(stderrOf(err)) {
		return leaseRefused(remote, remoteBranch, branch, err)
	}
	return err
}
