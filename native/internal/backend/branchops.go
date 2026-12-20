package backend

// Branches, tags and remotes (src/main/git/write/branches.ts, tags.ts and remotes.ts): made, renamed, moved
// and deleted here or on a remote.

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// mapInvalid turns a git failure whose output matches re into INVALID_ARGUMENT: the user's input was wrong.
func mapInvalid(err error, re *regexp.Regexp) error {
	var e *shared.AdarError
	if !errors.As(err, &e) || e.Code != shared.CodeGitFailed || !re.MatchString(e.Stderr+"\n"+e.Message) {
		return err
	}
	c := *e
	c.Code = shared.CodeInvalidArgument
	return &c
}

// optionalArg is Arg for a value that may be left out ("").
func optionalArg(v, what string) (string, error) {
	if v == "" {
		return "", nil
	}
	return Arg(v, what)
}

// gitNetwork runs a command that talks to a remote: without a timeout, and without a terminal to ask a
// password on (the askpass helper answers git, with feature 4's credentials).
func (b *Backend) gitNetwork(repo string, args []string, opts gitrun.RunOptions) (gitrun.Result, error) {
	opts.Timeout = -1
	env := map[string]string{"GIT_TERMINAL_PROMPT": "0"}
	for k, v := range opts.Env {
		env[k] = v
	}
	opts.Env = env
	return b.git(repo, args, opts)
}

// currentBranch is the branch checked out in repo, "" when HEAD is detached.
func (b *Backend) currentBranch(repo string) string {
	r, err := b.git(repo, []string{"symbolic-ref", "--quiet", "--short", "HEAD"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

// checkedOutElsewhere says whether branch is checked out in a worktree of repo.
func (b *Backend) checkedOutElsewhere(repo, branch string) bool {
	r, err := b.git(repo, []string{"worktree", "list", "--porcelain"}, gitrun.RunOptions{AllowFailure: true})
	if err != nil || r.Code != 0 {
		return false
	}
	return slices.ContainsFunc(strings.Split(r.Stdout, "\n"), func(l string) bool { return strings.TrimSpace(l) == "branch refs/heads/"+branch })
}

var (
	createBranchInvalid = regexp.MustCompile(`(?i)already exists|not a valid branch name|not a valid object name`)
	deleteBranchInvalid = regexp.MustCompile(`(?i)cannot delete branch .* (checked out|used by worktree)`)
	renameBranchInvalid = regexp.MustCompile(`(?i)already exists|not a valid branch name`)
	upstreamMissing     = regexp.MustCompile(`(?i)does not exist|not a valid|no such branch`)
	moveBranchInvalid   = regexp.MustCompile(`(?i)cannot lock ref|is at .* but expected`)
	tagInvalid          = regexp.MustCompile(`(?i)already exists|not a valid tag name|failed to resolve`)
	addRemoteInvalid    = regexp.MustCompile(`(?i)already exists|not a valid remote name`)
	noSuchRemote        = regexp.MustCompile(`(?i)no such remote`)
	renameRemoteInvalid = regexp.MustCompile(`(?i)already exists|no such remote|not a valid remote name`)
)

// CreateBranch makes a branch at startPoint (HEAD when ""), checking it out with opts.Checkout.
func (b *Backend) CreateBranch(repo, name, startPoint string, opts shared.CreateBranchOptions) error {
	branch, err := NameArg(name, "branch name")
	if err != nil {
		return err
	}
	start, err := optionalArg(startPoint, "start point")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		args := []string{"branch", branch}
		if opts.Checkout {
			args = []string{"checkout", "-b", branch}
		}
		if start != "" {
			args = append(args, start)
		}
		_, err := b.git(repo, args, gitrun.RunOptions{})
		return mapInvalid(reclassifyDirty(err), createBranchInvalid)
	})
}

// DeleteBranch deletes a local branch; opts.Force deletes it even when its commits are in no other branch.
func (b *Backend) DeleteBranch(repo, name string, opts shared.ForceOptions) error {
	branch, err := NameArg(name, "branch name")
	if err != nil {
		return err
	}
	flag := "-d"
	if opts.Force {
		flag = "-D"
	}
	return exclusive(repo, func() error {
		_, err := b.git(repo, []string{"branch", flag, branch}, gitrun.RunOptions{})
		return mapInvalid(err, deleteBranchInvalid)
	})
}

// RenameBranch renames a local branch.
func (b *Backend) RenameBranch(repo, oldName, newName string) error {
	from, err := NameArg(oldName, "branch name")
	if err != nil {
		return err
	}
	to, err := NameArg(newName, "new branch name")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		_, err := b.git(repo, []string{"branch", "-m", from, to}, gitrun.RunOptions{})
		return mapInvalid(err, renameBranchInvalid)
	})
}

// SetUpstream makes a branch track upstream ("origin/x"), or nothing when upstream is "".
func (b *Backend) SetUpstream(repo, branch, upstream string) error {
	br, err := NameArg(branch, "branch name")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		if upstream == "" {
			r, err := b.git(repo, []string{"branch", "--unset-upstream", br}, gitrun.RunOptions{AllowFailure: true})
			if err == nil && r.Code != 0 && !strings.Contains(strings.ToLower(r.Stderr), "has no upstream information") {
				_, err = b.git(repo, []string{"branch", "--unset-upstream", br}, gitrun.RunOptions{})
			}
			return err
		}
		up, err := Arg(upstream, "upstream")
		if err != nil {
			return err
		}
		r, err := b.git(repo, []string{"branch", "--set-upstream-to=" + up, br}, gitrun.RunOptions{AllowFailure: true})
		if err != nil || r.Code == 0 {
			return err
		}
		// A remote branch never pushed yet does not exist: write the config itself.
		if upstreamMissing.MatchString(r.Stderr) {
			if !b.refExists(repo, "refs/heads/"+br) {
				return notFound("Branch "+br+" does not exist", "")
			}
			remotes, err := b.listRemotes(repo)
			if err != nil {
				return err
			}
			if remote, rb, ok := SplitRemoteRef(up, remotes); ok {
				if _, err := b.git(repo, []string{"config", "branch." + br + ".remote", remote}, gitrun.RunOptions{}); err != nil {
					return err
				}
				_, err := b.git(repo, []string{"config", "branch." + br + ".merge", "refs/heads/" + rb}, gitrun.RunOptions{})
				return err
			}
		}
		_, err = b.git(repo, []string{"branch", "--set-upstream-to=" + up, br}, gitrun.RunOptions{})
		return err
	})
}

// FastForwardBranch moves a branch forward to to: with a merge when it is checked out, else its ref alone.
func (b *Backend) FastForwardBranch(repo, branch, to string) error {
	br, err := NameArg(branch, "branch name")
	if err != nil {
		return err
	}
	target, err := Arg(to, "target")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		if !b.refExists(repo, "refs/heads/"+br) {
			return notFound("Branch "+br+" does not exist", "")
		}
		if b.currentBranch(repo) == br {
			return b.worktreeCmd(repo, "merge", "--ff-only", target)
		}
		if b.checkedOutElsewhere(repo, br) {
			return invalidArgument(br + " is checked out in another worktree")
		}
		toSHA, err := b.resolveCommit(repo, target)
		if err != nil {
			return err
		}
		oldSHA, err := b.resolveCommit(repo, "refs/heads/"+br)
		if err != nil || oldSHA == toSHA {
			return err
		}
		r, err := b.git(repo, []string{"merge-base", "--is-ancestor", oldSHA, toSHA}, gitrun.RunOptions{OKCodes: []int{0, 1}})
		if err != nil {
			return err
		}
		if r.Code != 0 {
			return invalidArgument("Cannot fast-forward " + br + " to " + target + ": not a fast-forward")
		}
		_, err = b.git(repo, []string{"update-ref", "-m", "adar: fast-forward " + br + " to " + target, "refs/heads/" + br, toSHA, oldSHA}, gitrun.RunOptions{})
		return err
	})
}

// MoveBranch points a branch that is not checked out at to, refusing when it moved away from from since.
func (b *Backend) MoveBranch(repo, branch, to, from string) error {
	br, err := NameArg(branch, "branch name")
	if err != nil {
		return err
	}
	target, err := Arg(to, "target")
	if err != nil {
		return err
	}
	expected, err := Arg(from, "current commit")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		if !b.refExists(repo, "refs/heads/"+br) {
			return notFound("Branch "+br+" does not exist", "")
		}
		// A checked-out branch moves with its files (Reset): this moves the branch alone.
		if b.currentBranch(repo) == br || b.checkedOutElsewhere(repo, br) {
			return invalidArgument(br + " is checked out")
		}
		toSHA, err := b.resolveCommit(repo, target)
		if err != nil {
			return err
		}
		fromSHA, err := b.resolveCommit(repo, expected)
		if err != nil {
			return err
		}
		_, err = b.git(repo, []string{"update-ref", "-m", "adar: move " + br + " to " + target, "refs/heads/" + br, toSHA, fromSHA}, gitrun.RunOptions{})
		return mapInvalid(err, moveBranchInvalid)
	})
}

// Reset moves the current branch to target: keeping the changes staged (soft), unstaged (mixed) or not (hard),
// or the local changes that do not conflict (keep).
func (b *Backend) Reset(repo, target string, mode shared.ResetMode) error {
	t, err := Arg(target, "target")
	if err != nil {
		return err
	}
	if !slices.Contains([]shared.ResetMode{shared.ResetSoft, shared.ResetMixed, shared.ResetHard, shared.ResetKeep}, mode) {
		return invalidArgument("Invalid reset mode: " + string(mode))
	}
	return exclusive(repo, func() error {
		if _, err := b.resolveCommit(repo, t); err != nil {
			return err
		}
		return b.worktreeCmd(repo, "reset", "-q", "--"+string(mode), t, "--")
	})
}

// CreateTag tags a commit: annotated with opts.Message, else lightweight.
func (b *Backend) CreateTag(repo, name, sha string, opts shared.CreateTagOptions) error {
	tag, err := NameArg(name, "tag name")
	if err != nil {
		return err
	}
	target, err := Arg(sha, "commit")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		var err error
		if strings.TrimSpace(opts.Message) != "" {
			_, err = b.git(repo, []string{"tag", "-a", "-F", "-", "--cleanup=whitespace", tag, target}, gitrun.RunOptions{Input: []byte(opts.Message)})
		} else {
			_, err = b.git(repo, []string{"tag", tag, target}, gitrun.RunOptions{})
		}
		return mapInvalid(err, tagInvalid)
	})
}

// DeleteTag deletes a local tag.
func (b *Backend) DeleteTag(repo, name string) error {
	tag, err := NameArg(name, "tag name")
	if err != nil {
		return err
	}
	return exclusive(repo, func() error {
		_, err := b.git(repo, []string{"tag", "-d", tag}, gitrun.RunOptions{})
		return err
	})
}

// PushTag pushes a tag to a remote.
func (b *Backend) PushTag(repo, remote, name string) error {
	return b.pushRef(repo, remote, name, "tag name", "refs/tags/", false)
}

// DeleteRemoteTag deletes a tag on a remote.
func (b *Backend) DeleteRemoteTag(repo, remote, name string) error {
	return b.pushRef(repo, remote, name, "tag name", "refs/tags/", true)
}

// DeleteRemoteBranch deletes a branch on a remote.
func (b *Backend) DeleteRemoteBranch(repo, remote, branch string) error {
	return b.pushRef(repo, remote, strings.TrimPrefix(branch, "refs/heads/"), "branch name", "refs/heads/", true)
}

// pushRef pushes a ref to a remote, or deletes it there.
func (b *Backend) pushRef(repo, remote, name, what, prefix string, remove bool) error {
	r, err := Arg(remote, "remote")
	if err != nil {
		return err
	}
	n, err := NameArg(name, what)
	if err != nil {
		return err
	}
	args := []string{"push", r, prefix + n}
	if remove {
		args = []string{"push", r, "--delete", prefix + n}
	}
	_, err = b.gitNetwork(repo, args, gitrun.RunOptions{})
	return err
}

// AddRemote adds a remote.
func (b *Backend) AddRemote(repo, name, url string) error {
	return b.remoteCmd(repo, addRemoteInvalid, "add", name, url)
}

// RemoveRemote removes a remote and its remote-tracking branches.
func (b *Backend) RemoveRemote(repo, name string) error {
	return b.remoteCmd(repo, noSuchRemote, "remove", name, "")
}

// RenameRemote renames a remote.
func (b *Backend) RenameRemote(repo, oldName, newName string) error {
	to, err := NameArg(newName, "new remote name")
	if err != nil {
		return err
	}
	return b.remoteCmd(repo, renameRemoteInvalid, "rename", oldName, "", to)
}

// SetRemoteURL points a remote at another URL.
func (b *Backend) SetRemoteURL(repo, name, url string) error {
	return b.remoteCmd(repo, noSuchRemote, "set-url", name, url)
}

// remoteCmd runs git remote verb with a remote's name, then its URL when there is one and the other values.
func (b *Backend) remoteCmd(repo string, invalid *regexp.Regexp, verb, name, url string, rest ...string) error {
	n, err := NameArg(name, "remote name")
	if err != nil {
		return err
	}
	args := []string{"remote", verb, n}
	if verb == "add" || verb == "set-url" {
		u, err := Arg(strings.TrimSpace(url), "remote URL")
		if err != nil {
			return err
		}
		args = append(args, u)
	}
	args = append(args, rest...)
	return exclusive(repo, func() error {
		_, err := b.git(repo, args, gitrun.RunOptions{})
		return mapInvalid(err, invalid)
	})
}
