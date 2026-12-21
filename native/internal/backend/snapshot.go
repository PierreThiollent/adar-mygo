package backend

import (
	gitrun "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var reviewObject = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")

func (b *Backend) snapshotTree(repo, tip string) (string, error) {
	dir, e := os.MkdirTemp("", "adar-review-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	copyPath := filepath.Join(dir, "index")
	gp, e := gitAbsolute(repo, copyPath)
	if e != nil {
		return "", e
	}
	o := gitrun.RunOptions{Env: map[string]string{"GIT_INDEX_FILE": gp, "GIT_OPTIONAL_LOCKS": "0"}}
	gd, e := b.gitDir(repo)
	if e != nil {
		return "", e
	}
	if data, e := readNoFollow(filepath.Join(gd, "index")); e == nil {
		if e = os.WriteFile(copyPath, data, 0600); e != nil {
			return "", e
		}
	} else if _, e = b.git(repo, []string{"read-tree", tip}, o); e != nil {
		return "", e
	}
	if _, e = b.git(repo, []string{"add", "--all"}, o); e != nil {
		return "", e
	}
	r, e := b.git(repo, []string{"write-tree"}, o)
	if e != nil {
		return "", e
	}
	sha := strings.TrimSpace(r.Stdout)
	if !reviewObject.MatchString(sha) {
		return "", invalidArgument("Invalid snapshot")
	}
	return sha, nil
}

// PrepareWorkReview compares committed work and a throwaway snapshot against the branch base.
func (b *Backend) PrepareWorkReview(repo string, opts shared.WorkReviewOptions) (shared.WorkReviewRange, error) {
	var out shared.WorkReviewRange
	if _, e := b.assertRepo(repo); e != nil {
		return out, e
	}
	since := opts.Since
	if since != nil && (!reviewObject.MatchString(since.Tip) || !reviewObject.MatchString(since.Head)) {
		return out, invalidArgument("Invalid commit")
	}
	tip := activityRead(repo, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if !reviewObject.MatchString(tip) {
		return out, invalidArgument("This worktree has no commits yet")
	}
	out.Tip = tip
	out.Head = tip
	out.Base = tip
	out.SinceState = "none"
	branch := activityRead(repo, "symbolic-ref", "--quiet", "--short", "HEAD")
	if branch != "" {
		out.Branch = &branch
	}
	if base := activityBase(repo); base != "" && base != branch {
		out.BaseRef = &base
		if mb := activityRead(repo, "merge-base", tip, base); reviewObject.MatchString(mb) {
			out.Base = mb
		}
	}
	status, e := b.git(repo, []string{"status", "--porcelain", "-z", "--untracked-files=all", "--ignore-submodules=dirty"}, gitrun.RunOptions{Env: map[string]string{"GIT_OPTIONAL_LOCKS": "0"}})
	if e != nil {
		return out, e
	}
	n := CountStatus(status.Stdout)
	if n > 5000 {
		out.UncommittedLeftOut = n
	} else if n > 0 {
		out.Uncommitted = n
		e = exclusive(repo, func() error { var err error; out.Head, err = b.snapshotTree(repo, tip); return err })
		if e != nil {
			return out, e
		}
	}
	if since == nil {
		return out, nil
	}
	out.SinceState = "missing"
	if !activityOK(repo, "cat-file", "-e", since.Head) {
		return out, nil
	}
	out.Since = &since.Head
	out.SinceState = "ancestor"
	if since.Head == out.Head {
		return out, nil
	}
	if !activityOK(repo, "merge-base", "--is-ancestor", since.Tip, tip) {
		out.SinceState = "rewritten"
		return out, nil
	}
	rows := activityRead(repo, "rev-list", "--first-parent", "--parents", since.Tip+".."+tip)
	if rows != "" {
		out.OnlyMerges = since.Head == since.Tip && out.Head == tip
		for row := range strings.SplitSeq(rows, "\n") {
			out.SinceCommits++
			if len(strings.Fields(row)) <= 2 {
				out.OnlyMerges = false
			}
		}
	}
	return out, nil
}
