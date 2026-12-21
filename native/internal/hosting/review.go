package hosting

import (
	"strings"

	gitcmd "github.com/PierreThiollent/adar-mygo/native/internal/git"
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func (r repository) hasCommit(sha string) bool {
	res, err := runGit(r.dir, true, "cat-file", "-e", sha+"^{commit}")
	return err == nil && res.Code == 0
}

func (r repository) baseBehind(branch, sha string) bool {
	res, err := runGit(r.dir, true, "show-ref", "--verify", "--quiet", r.tracking(branch))
	return err != nil || res.Code != 0 || sha != "" && !r.hasCommit(sha)
}

// Fetch only missing commits. A fork goes into FETCH_HEAD, never a local branch.
func (r repository) fetchReview(n int, head, branch, baseSHA string) error {
	if r.hasCommit(head) && !r.baseBehind(branch, baseSHA) {
		return nil
	}
	err := gitcmd.Exclusive(r.dir, func() error {
		if r.baseBehind(branch, baseSHA) {
			if err := r.fetchBranch(branch); err != nil {
				return err
			}
		}
		if r.hasCommit(head) {
			return nil
		}
		src, err := r.source(n)
		if err != nil {
			return err
		}
		if !shared.IsSafeBranchName(src.head) {
			return invalid("The pull request has an unusable branch name")
		}
		if src.from != "" {
			return r.fetch(src.from, src.ref)
		}
		return r.fetchBranch(src.head)
	})
	if err != nil {
		return err
	}
	if !r.hasCommit(head) {
		return hostingError(shared.CodeNotFound, "The pull request moved on since Adar last looked. Refresh it and try again.")
	}
	return nil
}

func (r repository) prepareReview(n int, head, branch, baseSHA, since string) (shared.ReviewRange, error) {
	var result shared.ReviewRange
	if err := r.fetchReview(n, head, branch, baseSHA); err != nil {
		return result, err
	}
	baseRev := r.tracking(branch)
	if baseSHA != "" && r.hasCommit(baseSHA) {
		baseRev = baseSHA
	}
	base, err := runGit(r.dir, true, "merge-base", head, baseRev)
	if err != nil {
		return result, err
	}
	if base.Code != 0 || strings.TrimSpace(base.Stdout) == "" {
		base, err = runGit(r.dir, false, "rev-parse", "--verify", baseRev+"^{commit}")
		if err != nil {
			return result, err
		}
	}
	result.Base = strings.TrimSpace(base.Stdout)
	result.Head = head
	result.SinceState = shared.ReviewRangeSinceStateNone
	if since == "" {
		return result, nil
	}

	// A force push can leave the old commit reachable only by its ID.
	if !r.hasCommit(since) {
		err := gitcmd.Exclusive(r.dir, func() error {
			_, err := runGit(r.dir, true, "fetch", r.Remote, since)
			return err
		})
		if err != nil {
			return result, err
		}
		if !r.hasCommit(since) {
			result.SinceState = shared.ReviewRangeSinceStateMissing
			return result, nil
		}
	}
	result.Since = &since
	err = r.compareReview(&result, baseRev, since)
	return result, err
}

func (r repository) compareReview(result *shared.ReviewRange, baseRev, since string) error {
	ancestor, err := runGit(r.dir, true, "merge-base", "--is-ancestor", since, result.Head)
	if err != nil {
		return err
	}
	if ancestor.Code == 0 {
		commits, err := runGit(r.dir, false, "rev-list", "--first-parent", "--parents", since+".."+result.Head)
		if err != nil {
			return err
		}
		result.SinceState = shared.ReviewRangeSinceStateAncestor
		result.OnlyMerges = commits.Stdout != ""
		for line := range strings.Lines(commits.Stdout) {
			result.SinceCommits++
			if len(strings.Fields(line)) <= 2 {
				result.OnlyMerges = false
			}
		}
		return nil
	}

	// A rebase may have changed every commit ID without changing a patch.
	old, err := runGit(r.dir, true, "merge-base", since, baseRev)
	if err != nil {
		return err
	}
	from := strings.TrimSpace(old.Stdout)
	if old.Code != 0 || from == "" {
		from = result.Base
	}
	diff, err := runGit(r.dir, true, "range-diff", "--no-color", "-s", from+".."+since, result.Base+".."+result.Head)
	if err != nil {
		return err
	}
	result.SinceState = shared.ReviewRangeSinceStateRewritten
	if diff.Code == 0 {
		if shared.RangeDiffSame(diff.Stdout) {
			result.SinceState = shared.ReviewRangeSinceStateSameChanges
		}
		result.SinceCommits = shared.RangeDiffChanged(diff.Stdout)
	}
	return nil
}
