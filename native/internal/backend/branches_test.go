package backend

import (
	"regexp"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// branches.test.ts: checkout, branches, fast-forwards, resets and moves.

func current(t *testing.T, dir string) string {
	t.Helper()
	return strings.TrimSpace(git(t, dir, "symbolic-ref", "--quiet", "--short", "HEAD"))
}

func TestCheckout(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	none := shared.ForceOptions{}

	t.Run("checks out a local branch", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "branch", "feature")
		must(t, b.Checkout(dir, "feature", none))
		if c := current(t, dir); c != "feature" {
			t.Errorf("on %s", c)
		}
		must(t, b.Checkout(dir, "refs/heads/main", none))
		if c := current(t, dir); c != "main" {
			t.Errorf("on %s", c)
		}
	})

	t.Run("creates a tracking branch for a remote branch, or checks out the existing local one", func(t *testing.T) {
		_, repo, clone := cloneSetup(t)
		other := clone()
		git(t, other, "checkout", "-q", "-b", "feature/x")
		commitFile(t, other, "x.txt", "x\n", "x")
		git(t, other, "push", "-q", "origin", "feature/x")
		git(t, repo, "fetch", "-q")

		must(t, b.Checkout(repo, "origin/feature/x", none))
		if c := current(t, repo); c != "feature/x" {
			t.Errorf("on %s", c)
		}
		if up := strings.TrimSpace(git(t, repo, "rev-parse", "--abbrev-ref", "feature/x@{upstream}")); up != "origin/feature/x" {
			t.Errorf("upstream %s", up)
		}
		must(t, b.Checkout(repo, "main", none))
		must(t, b.Checkout(repo, "origin/feature/x", none))
		if c := current(t, repo); c != "feature/x" {
			t.Errorf("on %s", c)
		}
		// origin/HEAD → origin/main → existing local main
		must(t, b.Checkout(repo, "origin/HEAD", none))
		if c := current(t, repo); c != "main" {
			t.Errorf("on %s", c)
		}
	})

	t.Run("detaches HEAD for tags and shas", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "tag", "v1")
		commitFile(t, dir, "a.txt", "b\n", "b")
		must(t, b.Checkout(dir, "v1", none))
		if head(t, dir, "HEAD") != first || strings.TrimSpace(git(t, dir, "rev-parse", "--abbrev-ref", "HEAD")) != "HEAD" {
			t.Error("not detached at v1")
		}
		must(t, b.Checkout(dir, "main", none))
		must(t, b.Checkout(dir, first[:10], none))
		if head(t, dir, "HEAD") != first {
			t.Error("not at the sha")
		}
		expectCode(t, b.Checkout(dir, "does-not-exist", none), shared.CodeNotFound)
	})

	t.Run("reports local changes that would be overwritten as DIRTY_WORKTREE, and force discards them", func(t *testing.T) {
		dir := initRepo(t)
		// A file name containing "conflict" must not confuse the classification.
		commitFile(t, dir, "conflict.txt", "main\n", "main")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "conflict.txt", "other\n", "other")
		git(t, dir, "checkout", "-q", "main")
		write(t, dir, "conflict.txt", "local edit\n")
		e := expectCode(t, b.Checkout(dir, "other", none), shared.CodeDirtyWorktree)
		if !strings.Contains(e.Stderr, "would be overwritten") || current(t, dir) != "main" {
			t.Errorf("got %+v", e)
		}
		must(t, b.Checkout(dir, "other", shared.ForceOptions{Force: true}))
		if current(t, dir) != "other" || read(t, dir, "conflict.txt") != "other\n" {
			t.Error("force did not discard")
		}
	})

	t.Run("rejects option-looking refs", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		expectCode(t, b.Checkout(dir, "--orphan=x", none), shared.CodeInvalidArgument)
	})
}

func TestBranches(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("creates (with and without checkout), renames and deletes branches", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, "a.txt", "b\n", "b")

		must(t, b.CreateBranch(dir, "from-first", first, shared.CreateBranchOptions{}))
		if head(t, dir, "from-first") != first || current(t, dir) != "main" {
			t.Error("from-first")
		}
		must(t, b.CreateBranch(dir, "topic", "", shared.CreateBranchOptions{Checkout: true}))
		if current(t, dir) != "topic" {
			t.Error("not on topic")
		}
		for _, name := range []string{"topic", "bad name", "-x"} {
			expectCode(t, b.CreateBranch(dir, name, "", shared.CreateBranchOptions{}), shared.CodeInvalidArgument)
		}
		must(t, b.RenameBranch(dir, "topic", "topic-renamed"))
		if current(t, dir) != "topic-renamed" {
			t.Error("not renamed")
		}
		must(t, b.Checkout(dir, "main", shared.ForceOptions{}))
		must(t, b.DeleteBranch(dir, "topic-renamed", shared.ForceOptions{}))
		if strings.TrimSpace(git(t, dir, "branch", "--list", "topic-renamed")) != "" {
			t.Error("not deleted")
		}
	})

	t.Run("needs force to delete an unmerged branch", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "unmerged")
		commitFile(t, dir, "b.txt", "b\n", "b")
		git(t, dir, "checkout", "-q", "main")
		e := expectCode(t, b.DeleteBranch(dir, "unmerged", shared.ForceOptions{}), shared.CodeGitFailed)
		if !strings.Contains(e.Stderr+" "+e.Message, "not fully merged") {
			t.Errorf("got %+v", e)
		}
		must(t, b.DeleteBranch(dir, "unmerged", shared.ForceOptions{Force: true}))
		if strings.TrimSpace(git(t, dir, "branch", "--list", "unmerged")) != "" {
			t.Error("not deleted")
		}
	})

	t.Run("sets and unsets upstreams (including a remote branch that does not exist yet)", func(t *testing.T) {
		_, repo, _ := cloneSetup(t)
		git(t, repo, "branch", "local-only")
		must(t, b.SetUpstream(repo, "local-only", "origin/main"))
		if up := strings.TrimSpace(git(t, repo, "rev-parse", "--abbrev-ref", "local-only@{upstream}")); up != "origin/main" {
			t.Errorf("upstream %s", up)
		}
		// "" stands for the TS null: no upstream.
		must(t, b.SetUpstream(repo, "local-only", ""))
		if regexp.MustCompile(`(?m)^branch\.local-only\.`).MatchString(git(t, repo, "config", "--list", "--local")) {
			t.Error("still configured")
		}
		// Unsetting twice is a no-op.
		must(t, b.SetUpstream(repo, "local-only", ""))
		must(t, b.SetUpstream(repo, "local-only", "origin/not-pushed-yet"))
		if r := strings.TrimSpace(git(t, repo, "config", "branch.local-only.remote")); r != "origin" {
			t.Errorf("remote %s", r)
		}
		if m := strings.TrimSpace(git(t, repo, "config", "branch.local-only.merge")); m != "refs/heads/not-pushed-yet" {
			t.Errorf("merge %s", m)
		}
	})
}

func TestFastForwardBranch(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("fast-forwards a branch that is not checked out, and the current one", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "branch", "behind")
		second := commitFile(t, dir, "a.txt", "b\n", "b")
		must(t, b.FastForwardBranch(dir, "behind", "main"))
		if head(t, dir, "behind") != second || !strings.HasPrefix(strings.TrimSpace(git(t, dir, "reflog", "-1", "--format=%gs", "behind")), "adar: fast-forward") {
			t.Error("behind not fast-forwarded")
		}
		git(t, dir, "checkout", "-q", "-b", "cur", first)
		must(t, b.FastForwardBranch(dir, "cur", "main"))
		if head(t, dir, "HEAD") != second || status(t, dir) != "" {
			t.Error("cur not fast-forwarded")
		}
	})

	t.Run("refuses when it is not a fast-forward", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "diverged")
		tip := commitFile(t, dir, "d.txt", "d\n", "d")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "m.txt", "m\n", "m")
		e := expectCode(t, b.FastForwardBranch(dir, "diverged", "main"), shared.CodeInvalidArgument)
		if !strings.Contains(e.Message, "not a fast-forward") || head(t, dir, "diverged") != tip {
			t.Errorf("got %+v", e)
		}
	})
}

func TestReset(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("supports soft, mixed and hard", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, "a.txt", "b\n", "b")
		third := commitFile(t, dir, "a.txt", "c\n", "c")

		must(t, b.Reset(dir, first, shared.ResetSoft))
		if head(t, dir, "HEAD") != first || status(t, dir) != "M  a.txt" {
			t.Errorf("soft: %s", status(t, dir))
		}
		git(t, dir, "reset", "-q", "--hard", third)
		must(t, b.Reset(dir, first, shared.ResetMixed))
		if status(t, dir) != " M a.txt" || read(t, dir, "a.txt") != "c\n" {
			t.Errorf("mixed: %s", status(t, dir))
		}
		git(t, dir, "reset", "-q", "--hard", third)
		must(t, b.Reset(dir, "HEAD~1", shared.ResetHard))
		if status(t, dir) != "" || read(t, dir, "a.txt") != "b\n" {
			t.Errorf("hard: %s", status(t, dir))
		}
		expectCode(t, b.Reset(dir, "nope", shared.ResetHard), shared.CodeNotFound)
		expectCode(t, b.Reset(dir, first, "sideways"), shared.CodeInvalidArgument)
	})

	t.Run("keep: moves the files with HEAD but keeps local changes, and refuses when one is in the way", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, "b.txt", "b\n", "b")
		write(t, dir, "c.txt", "local\n")
		git(t, dir, "add", "c.txt")
		must(t, b.Reset(dir, first, shared.ResetKeep))
		if head(t, dir, "HEAD") != first || exists(dir, "b.txt") || read(t, dir, "c.txt") != "local\n" {
			t.Error("keep did not keep")
		}
		second := commitFile(t, dir, "a.txt", "a2\n", "a2")
		write(t, dir, "a.txt", "mine\n")
		expectCode(t, b.Reset(dir, first, shared.ResetKeep), shared.CodeDirtyWorktree)
		if head(t, dir, "HEAD") != second {
			t.Error("HEAD moved")
		}
	})
}

func TestMoveBranch(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("moves a branch that is not checked out, only from where Adar saw it", func(t *testing.T) {
		dir := initRepo(t)
		first := commitFile(t, dir, "a.txt", "a\n", "a")
		second := commitFile(t, dir, "a.txt", "b\n", "b")
		git(t, dir, "branch", "other", second)
		must(t, b.MoveBranch(dir, "other", first, second))
		if head(t, dir, "other") != first || strings.TrimSpace(git(t, dir, "reflog", "-1", "--format=%gs", "other")) != "adar: move other to "+first {
			t.Error("not moved")
		}
		// It moved since: refused.
		expectCode(t, b.MoveBranch(dir, "other", second, second), shared.CodeInvalidArgument)
		if head(t, dir, "other") != first {
			t.Error("moved anyway")
		}
		// The checked-out branch moves with a reset, not this.
		if e := expectCode(t, b.MoveBranch(dir, "main", first, second), shared.CodeInvalidArgument); !strings.Contains(e.Message, "checked out") {
			t.Errorf("message %q", e.Message)
		}
		expectCode(t, b.MoveBranch(dir, "nope", first, second), shared.CodeNotFound)
		expectCode(t, b.MoveBranch(dir, "-x", first, second), shared.CodeInvalidArgument)
	})
}
