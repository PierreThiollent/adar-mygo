package backend

import (
	"strings"

	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
)

// changeWorktree serialises writes and rejects missing or non-repository working directories.
func (b *Backend) changeWorktree(repo string, fn func() error) error {
	return exclusive(repo, func() error {
		if _, err := b.assertRepo(repo); err != nil {
			return err
		}
		return fn()
	})
}

// runPaths sends literal file names through stdin, including names with newlines or leading dashes.
func (b *Backend) runPaths(repo string, paths []string, args ...string) error {
	if len(paths) == 0 {
		return nil
	}
	args = append(args, "--pathspec-from-file=-", "--pathspec-file-nul")
	_, err := b.git(repo, args, gitrun.RunOptions{Input: []byte(strings.Join(paths, "\x00")), Env: literalPathspecs})
	return err
}

// StageFiles adds the selected paths, including deletions.
func (b *Backend) StageFiles(repo string, paths []string) error {
	list, err := RepoPaths(repo, paths)
	if err != nil || len(list) == 0 {
		return err
	}
	return b.changeWorktree(repo, func() error { return b.runPaths(repo, list, "add", "-A") })
}

// StageAll leaves unmerged entries alone: adding them would resolve the conflicts with their markers intact.
func (b *Backend) StageAll(repo string) error {
	return b.changeWorktree(repo, func() error { return b.changeAllStaging(repo, true) })
}

// UnstageFiles restores the selected index entries, or removes them before the first commit.
func (b *Backend) UnstageFiles(repo string, paths []string) error {
	list, err := RepoPaths(repo, paths)
	if err != nil || len(list) == 0 {
		return err
	}
	return b.changeWorktree(repo, func() error { return b.unstage(repo, list) })
}

// UnstageAll clears the staged changes without ending an in-progress merge or cherry-pick.
func (b *Backend) UnstageAll(repo string) error {
	return b.changeWorktree(repo, func() error { return b.unstage(repo, nil) })
}

// unstage uses a nil list for the entire index. An unborn branch has no tree to restore from.
func (b *Backend) unstage(repo string, paths []string) error {
	head, err := b.git(repo, []string{"rev-parse", "--verify", "--quiet", "HEAD"}, gitrun.RunOptions{OKCodes: []int{0, 1}})
	if err != nil {
		return err
	}
	if head.Code != 0 {
		args := []string{"rm", "--cached", "-r", "-q", "--ignore-unmatch"}
		if paths != nil {
			return b.runPaths(repo, paths, args...)
		}
		_, err = b.git(repo, append(args, "--", "."), gitrun.RunOptions{Env: literalPathspecs})
		return err
	}
	if paths != nil {
		return b.runPaths(repo, paths, "restore", "--staged")
	}
	return b.changeAllStaging(repo, false)
}

// changeAllStaging uses an explicit inclusion list during conflicts: exclusions
// alone do not keep git add from picking up unmerged index entries.
func (b *Backend) changeAllStaging(repo string, stage bool) error {
	r, err := b.git(repo, []string{"ls-files", "-u", "-z"}, gitrun.RunOptions{})
	if err != nil {
		return err
	}
	skip := map[string]bool{}
	for rec := range strings.SplitSeq(r.Stdout, "\x00") {
		if _, path, ok := strings.Cut(rec, "\t"); ok {
			skip[path] = true
		}
	}
	if len(skip) == 0 {
		// A pathspec keeps reset from clearing MERGE_HEAD and CHERRY_PICK_HEAD.
		args := []string{"reset", "-q", "--", "."}
		if stage {
			args = []string{"add", "-A"}
		}
		_, err = b.git(repo, args, gitrun.RunOptions{Env: literalPathspecs})
		return err
	}
	args := []string{"diff", "--cached", "--name-only", "--no-renames", "-z"}
	action := []string{"restore", "--staged"}
	if stage {
		args = []string{"ls-files", "-z", "--modified", "--deleted", "--others", "--exclude-standard", "--directory", "--no-empty-directory"}
		action = []string{"add", "-A"}
	}
	r, err = b.git(repo, args, gitrun.RunOptions{})
	if err != nil {
		return err
	}
	var paths []string
	for p := range strings.SplitSeq(r.Stdout, "\x00") {
		if p != "" && !skip[p] {
			paths = append(paths, p)
			skip[p] = true
		}
	}
	return b.runPaths(repo, paths, action...)
}
