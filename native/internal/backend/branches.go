package backend

// Branches and HEAD (src/main/git/write/branches.ts): checking out.

import (
	"errors"
	"regexp"
	"strings"
	"sync"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// repoLocks serialise the commands that change a repository (no index.lock races).
var repoLocks sync.Map

// exclusive runs fn while no other change runs in repo.
func exclusive(repo string, fn func() error) error {
	m, _ := repoLocks.LoadOrStore(repo, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

var dirtyRe = regexp.MustCompile(`(?i)would be overwritten|commit your changes or stash them|please move or remove them|you have unstaged changes|your local changes to the following files|not uptodate\. cannot merge`)

// reclassifyDirty turns a refusal because of local changes into DIRTY_WORKTREE (the runner checks "conflict"
// first, which a file name such as conflict.txt holds).
func reclassifyDirty(err error) error {
	var e *shared.AdarError
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case shared.CodeDirtyWorktree, shared.CodeAuthFailed, shared.CodeNetwork, shared.CodeCancelled:
		return err
	}
	text := e.Stderr + "\n" + e.Message
	if !dirtyRe.MatchString(text) {
		return err
	}
	c := *e
	c.Code = shared.CodeDirtyWorktree
	if m, ok := gitrun.FriendlyMessage(shared.CodeDirtyWorktree, text); ok {
		c.Message = m
	}
	return &c
}

// worktreeCmd runs a command that changes the worktree, a refusal because of local changes as DIRTY_WORKTREE.
func (b *Backend) worktreeCmd(repo string, args ...string) error {
	_, err := b.git(repo, args, gitrun.RunOptions{})
	if err != nil {
		return reclassifyDirty(err)
	}
	return nil
}

// refExists reports whether a full ref exists.
func (b *Backend) refExists(repo, fullRef string) bool {
	r, err := b.git(repo, []string{"show-ref", "--verify", "--quiet", fullRef}, gitrun.RunOptions{AllowFailure: true})
	return err == nil && r.Code == 0
}

// listRemotes are the remotes' names.
func (b *Backend) listRemotes(repo string) ([]string, error) {
	r, err := b.git(repo, []string{"remote"}, gitrun.RunOptions{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(r.Stdout, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out, nil
}

// resolveCommit is the full sha of a commit-ish; NOT_FOUND when it does not resolve.
func (b *Backend) resolveCommit(repo, rev string) (string, error) {
	r, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", rev + "^{commit}"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(r.Stdout)
	if r.Code != 0 || sha == "" {
		return "", notFound("Unknown revision: "+rev, "")
	}
	return sha, nil
}

// derefRemoteHead is the branch a remote's HEAD points at ("origin/HEAD" → "origin/main").
func (b *Backend) derefRemoteHead(repo, ref string) string {
	r, err := b.git(repo, []string{"symbolic-ref", "--quiet", "refs/remotes/" + ref}, gitrun.RunOptions{AllowFailure: true})
	target := strings.TrimSpace(r.Stdout)
	if err == nil && r.Code == 0 && strings.HasPrefix(target, "refs/remotes/") {
		return strings.TrimPrefix(target, "refs/remotes/")
	}
	return ref
}

// Checkout checks out a local branch, a remote branch (its local branch, made to track it when missing) or a
// commit (detached).
func (b *Backend) Checkout(repo, ref string, opts shared.ForceOptions) error {
	if _, err := b.assertRepo(repo); err != nil {
		return err
	}
	raw, err := Arg(ref, "ref")
	if err != nil {
		return err
	}
	var force []string
	if opts.Force {
		force = []string{"--force"}
	}
	return exclusive(repo, func() error {
		local := strings.TrimPrefix(raw, "refs/heads/")
		if b.refExists(repo, "refs/heads/"+local) {
			return b.worktreeCmd(repo, append(append([]string{"checkout"}, force...), local, "--")...)
		}
		target := strings.TrimPrefix(raw, "refs/remotes/")
		if b.refExists(repo, "refs/remotes/"+target) {
			remotes, err := b.listRemotes(repo)
			if err != nil {
				return err
			}
			_, branch, ok := SplitRemoteRef(target, remotes)
			if ok && branch == "HEAD" {
				target = b.derefRemoteHead(repo, target)
				_, branch, ok = SplitRemoteRef(target, remotes)
			}
			if !ok {
				// The remote-tracking ref of a remote no longer configured: after its first segment.
				_, branch, _ = strings.Cut(target, "/")
			}
			if branch != "" && branch != "HEAD" {
				if b.refExists(repo, "refs/heads/"+branch) {
					return b.worktreeCmd(repo, append(append([]string{"checkout"}, force...), branch, "--")...)
				}
				return b.worktreeCmd(repo, append(append([]string{"checkout"}, force...), "-b", branch, "--track", target, "--")...)
			}
		}
		if _, err := b.resolveCommit(repo, raw); err != nil {
			return err
		}
		return b.worktreeCmd(repo, append(append([]string{"checkout"}, force...), "--detach", raw, "--")...)
	})
}
