package backend

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// operations.test.ts: merge, rebase, cherry-pick, revert and the continue / skip / abort of each.

// conflictRepo: main: base → "ours" change on f.txt; other: base → "theirs" change on f.txt.
func conflictRepo(t *testing.T) string {
	t.Helper()
	dir := initRepo(t)
	commitFile(t, dir, "f.txt", "base\n", "base")
	git(t, dir, "checkout", "-q", "-b", "other")
	commitFile(t, dir, "f.txt", "theirs\n", "theirs change", map[string]string{"GIT_AUTHOR_NAME": "Original Author", "GIT_AUTHOR_EMAIL": "orig@example.com"})
	git(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "f.txt", "ours\n", "ours change")
	return dir
}

func opIs(t *testing.T, what string, res shared.OperationResult, err error, ok bool, conflicts []string, state shared.RepoOperationState) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if res.OK != ok || state != "" && res.State != state || conflicts != nil && !slices.Equal(res.Conflicts, conflicts) || conflicts == nil && ok && len(res.Conflicts) != 0 {
		t.Errorf("%s: %+v", what, res)
	}
}

func parentsOf(t *testing.T, dir string) int {
	return len(strings.Fields(git(t, dir, "log", "-1", "--format=%P")))
}

func TestMerge(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	none := shared.ContinueOptions{}

	t.Run("fast-forwards by default and creates a merge commit with noFf", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "feature")
		tip := commitFile(t, dir, "b.txt", "b\n", "b")
		git(t, dir, "checkout", "-q", "main")
		git(t, dir, "branch", "main2")

		res, err := b.Merge(dir, "feature", shared.MergeOptions{})
		opIs(t, "ff", res, err, true, nil, shared.RepoOperationStateNone)
		if head(t, dir, "HEAD") != tip {
			t.Error("not fast-forwarded")
		}
		git(t, dir, "checkout", "-q", "main2")
		res, err = b.Merge(dir, "feature", shared.MergeOptions{NoFF: true, Message: "Merge feature into main2"})
		opIs(t, "no-ff", res, err, true, nil, "")
		if parentsOf(t, dir) != 2 || subjects(t, dir, "HEAD")[0] != "Merge feature into main2" {
			t.Error("no merge commit")
		}
		again, err := b.Merge(dir, "feature", shared.MergeOptions{})
		if err != nil || !again.OK || !regexp.MustCompile(`(?i)up to date`).MatchString(again.Message) {
			t.Errorf("again %+v, %v", again, err)
		}
	})

	t.Run("squash merges without committing", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "feature")
		commitFile(t, dir, "b.txt", "b\n", "b")
		commitFile(t, dir, "c.txt", "c\n", "c")
		git(t, dir, "checkout", "-q", "main")
		res, err := b.Merge(dir, "feature", shared.MergeOptions{Squash: true})
		opIs(t, "squash", res, err, true, nil, shared.RepoOperationStateNone)
		if s := status(t, dir); s != "A  b.txt\nA  c.txt" {
			t.Errorf("status %q", s)
		}
		_, err = b.Merge(dir, "feature", shared.MergeOptions{Squash: true, NoFF: true})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("stops on conflicts, resolves with content and continues", func(t *testing.T) {
		dir := conflictRepo(t)
		res, err := b.Merge(dir, "other", shared.MergeOptions{})
		opIs(t, "merge", res, err, false, []string{"f.txt"}, shared.RepoOperationStateMerge)
		v, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		if v.Path != "f.txt" || v.Kind != shared.ConflictBothModified || deref(v.Base) != "base\n" || deref(v.Ours) != "ours\n" || deref(v.Theirs) != "theirs\n" ||
			v.OursLabel != "main" || v.TheirsLabel != "other" || v.Binary || !strings.Contains(deref(v.Merged), "<<<<<<<") {
			t.Errorf("versions %+v", v)
		}
		early, err := b.ContinueOperation(dir, none)
		opIs(t, "early continue", early, err, false, []string{"f.txt"}, shared.RepoOperationStateMerge)
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "resolved\n"}))
		if read(t, dir, "f.txt") != "resolved\n" {
			t.Error("not written")
		}
		done, err := b.ContinueOperation(dir, none)
		opIs(t, "continue", done, err, true, nil, shared.RepoOperationStateNone)
		if strings.TrimSpace(git(t, dir, "log", "-1", "--format=%B")) != "Merge branch 'other'" || parentsOf(t, dir) != 2 {
			t.Error("merge commit")
		}
	})

	t.Run("continues a merge with a custom message and aborts another", func(t *testing.T) {
		dir := conflictRepo(t)
		b.Merge(dir, "other", shared.MergeOptions{})
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveTheirs}))
		if read(t, dir, "f.txt") != "theirs\n" {
			t.Error("theirs")
		}
		res, err := b.ContinueOperation(dir, shared.ContinueOptions{Message: "Custom merge\n\n#42 kept"})
		opIs(t, "continue", res, err, true, nil, "")
		if strings.TrimSpace(git(t, dir, "log", "-1", "--format=%B")) != "Custom merge\n\n#42 kept" {
			t.Error("message")
		}
		git(t, dir, "reset", "-q", "--hard", "HEAD~1")
		before := head(t, dir, "HEAD")
		b.Merge(dir, "other", shared.MergeOptions{})
		must(t, b.AbortOperation(dir))
		if head(t, dir, "HEAD") != before || status(t, dir) != "" {
			t.Error("not aborted")
		}
		expectCode(t, b.AbortOperation(dir), shared.CodeInvalidArgument)
	})

	t.Run("resolves modify/delete conflicts by keeping or deleting the file", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		commitFile(t, dir, "g.txt", "g\n", "g")
		git(t, dir, "checkout", "-q", "-b", "other")
		git(t, dir, "rm", "-q", "f.txt", "g.txt")
		git(t, dir, "commit", "-q", "-m", "delete both")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "changed\n", "change f")
		commitFile(t, dir, "g.txt", "changed\n", "change g")
		res, err := b.Merge(dir, "other", shared.MergeOptions{})
		must(t, err)
		got := slices.Clone(res.Conflicts)
		sort.Strings(got)
		if !slices.Equal(got, []string{"f.txt", "g.txt"}) {
			t.Errorf("conflicts %q", got)
		}
		v, err := b.ConflictVersions(dir, "f.txt")
		if err != nil || v.Kind != shared.ConflictDeletedByThem || v.Theirs != nil {
			t.Errorf("versions %+v, %v", v, err)
		}
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveTheirs})) // their side deleted it
		if exists(dir, "f.txt") {
			t.Error("f.txt still there")
		}
		must(t, b.ResolveConflict(dir, "g.txt", shared.ConflictResolution{Kind: shared.ResolveOurs}))
		if read(t, dir, "g.txt") != "changed\n" {
			t.Error("g.txt")
		}
		if res, err := b.ContinueOperation(dir, none); err != nil || !res.OK {
			t.Errorf("continue %+v, %v", res, err)
		}
		if strings.TrimSpace(git(t, dir, "ls-files")) != "g.txt" {
			t.Error("files")
		}
	})

	t.Run("markResolved stages files as they are", func(t *testing.T) {
		dir := conflictRepo(t)
		b.Merge(dir, "other", shared.MergeOptions{})
		write(t, dir, "f.txt", "hand edited\n")
		must(t, b.MarkResolved(dir, []string{"f.txt"}))
		_, err := b.ConflictVersions(dir, "f.txt")
		expectCode(t, err, shared.CodeNotFound)
		if res, err := b.ContinueOperation(dir, none); err != nil || !res.OK || read(t, dir, "f.txt") != "hand edited\n" {
			t.Errorf("continue %+v, %v", res, err)
		}
	})

	t.Run("surfaces untracked files that would be overwritten as DIRTY_WORKTREE", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "feature")
		commitFile(t, dir, "new.txt", "from feature\n", "add new")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "m.txt", "m\n", "m")
		write(t, dir, "new.txt", "untracked local\n")
		_, err := b.Merge(dir, "feature", shared.MergeOptions{})
		expectCode(t, err, shared.CodeDirtyWorktree)
	})
}

func TestRebase(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("rebases cleanly and reports up to date", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "checkout", "-q", "-b", "feature")
		commitFile(t, dir, "f.txt", "f\n", "feature work")
		git(t, dir, "checkout", "-q", "main")
		mainTip := commitFile(t, dir, "m.txt", "m\n", "main work")
		git(t, dir, "checkout", "-q", "feature")
		write(t, dir, "dirty.txt", "autostash me\n")
		git(t, dir, "add", "dirty.txt")
		res, err := b.Rebase(dir, "main")
		opIs(t, "rebase", res, err, true, nil, shared.RepoOperationStateNone)
		if head(t, dir, "HEAD~1") != mainTip || !exists(dir, "dirty.txt") {
			t.Error("rebase result")
		}
		if res, err := b.Rebase(dir, "main"); err != nil || !res.OK {
			t.Errorf("again %+v, %v", res, err)
		}
	})

	t.Run("stops on conflicts with labels, then skip finishes it", func(t *testing.T) {
		dir := conflictRepo(t)
		git(t, dir, "checkout", "-q", "other")
		commitFile(t, dir, "other2.txt", "x\n", "other second")
		res, err := b.Rebase(dir, "main")
		// git writes rebase-merge/interactive for plain merge-backend rebases too: still a plain rebase.
		opIs(t, "rebase", res, err, false, []string{"f.txt"}, shared.RepoOperationStateRebase)
		v, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		if v.OursLabel != "main (upstream)" || !regexp.MustCompile(`^[0-9a-f]{7,} theirs change$`).MatchString(v.TheirsLabel) || deref(v.Ours) != "ours\n" || deref(v.Theirs) != "theirs\n" {
			t.Errorf("versions %+v", v)
		}
		skipped, err := b.SkipOperation(dir)
		opIs(t, "skip", skipped, err, true, nil, shared.RepoOperationStateNone)
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"other second", "ours change", "base"}) {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("aborts a conflicted rebase", func(t *testing.T) {
		dir := conflictRepo(t)
		git(t, dir, "checkout", "-q", "other")
		before := head(t, dir, "HEAD")
		b.Rebase(dir, "main")
		must(t, b.AbortOperation(dir))
		if head(t, dir, "HEAD") != before || current(t, dir) != "other" {
			t.Error("not aborted")
		}
	})

	t.Run("continues with a new message, keeping the original author", func(t *testing.T) {
		dir := conflictRepo(t)
		git(t, dir, "checkout", "-q", "other")
		b.Rebase(dir, "main")
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "merged\n"}))
		res, err := b.ContinueOperation(dir, shared.ContinueOptions{Message: "Reworded during rebase\n\n#7 stays"})
		opIs(t, "continue", res, err, true, nil, shared.RepoOperationStateNone)
		if got := strings.TrimSpace(git(t, dir, "log", "-1", "--format=%an|%B")); got != "Original Author|Reworded during rebase\n\n#7 stays" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("drops a commit that becomes empty when continuing", func(t *testing.T) {
		dir := conflictRepo(t)
		git(t, dir, "checkout", "-q", "other")
		b.Rebase(dir, "main")
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveOurs}))
		res, err := b.ContinueOperation(dir, shared.ContinueOptions{})
		opIs(t, "continue", res, err, true, nil, shared.RepoOperationStateNone)
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"ours change", "base"}) {
			t.Errorf("subjects %q", got)
		}
	})
}

func TestCherryPick(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("picks several commits oldest first regardless of the given order", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "base")
		git(t, dir, "checkout", "-q", "-b", "source")
		c1 := commitFile(t, dir, "one.txt", "1\n", "one")
		c2 := commitFile(t, dir, "two.txt", "2\n", "two")
		c3 := commitFile(t, dir, "three.txt", "3\n", "three")
		git(t, dir, "checkout", "-q", "main")
		res, err := b.CherryPick(dir, []string{c3, c1, c2}, shared.CherryPickOptions{})
		opIs(t, "pick", res, err, true, nil, shared.RepoOperationStateNone)
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"three", "two", "one", "base"}) {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("orders commits made in the same second topologically", func(t *testing.T) {
		dir := initRepo(t)
		same := map[string]string{"GIT_AUTHOR_DATE": "1700000000 +0000", "GIT_COMMITTER_DATE": "1700000000 +0000"}
		commitFile(t, dir, "a.txt", "a\n", "base", same)
		git(t, dir, "checkout", "-q", "-b", "source")
		var shas []string
		for _, n := range []string{"one", "two", "three", "four"} {
			shas = append(shas, commitFile(t, dir, n+".txt", n+"\n", n, same))
		}
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "m.txt", "m\n", "main work", same)
		res, err := b.CherryPick(dir, []string{shas[2], shas[0], shas[3], shas[1]}, shared.CherryPickOptions{})
		opIs(t, "pick", res, err, true, nil, "")
		if got := subjects(t, dir, "HEAD")[:4]; !slices.Equal(got, []string{"four", "three", "two", "one"}) {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("skips commits that are already applied", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "base")
		git(t, dir, "checkout", "-q", "-b", "source")
		c1 := commitFile(t, dir, "one.txt", "1\n", "one")
		c2 := commitFile(t, dir, "two.txt", "2\n", "two")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "one.txt", "1\n", "one again")
		res, err := b.CherryPick(dir, []string{c1, c2}, shared.CherryPickOptions{})
		opIs(t, "pick", res, err, true, nil, "")
		if !strings.Contains(res.Message, "Skipped 1 commit") {
			t.Errorf("message %q", res.Message)
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"two", "one again", "base"}) {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("stops on conflicts and continues", func(t *testing.T) {
		dir := conflictRepo(t)
		theirs := head(t, dir, "other")
		res, err := b.CherryPick(dir, []string{theirs}, shared.CherryPickOptions{})
		opIs(t, "pick", res, err, false, []string{"f.txt"}, shared.RepoOperationStateCherryPick)
		v, err := b.ConflictVersions(dir, "f.txt")
		if err != nil || v.OursLabel != "main" || !strings.HasSuffix(v.TheirsLabel, "theirs change") {
			t.Errorf("versions %+v, %v", v, err)
		}
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "both\n"}))
		done, err := b.ContinueOperation(dir, shared.ContinueOptions{Message: "Picked with edits"})
		opIs(t, "continue", done, err, true, nil, shared.RepoOperationStateNone)
		if got := strings.TrimSpace(git(t, dir, "log", "-1", "--format=%an|%s")); got != "Original Author|Picked with edits" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("continues a multi-commit cherry-pick after a conflict, with and without a message", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		git(t, dir, "checkout", "-q", "-b", "source")
		c1 := commitFile(t, dir, "f.txt", "source\n", "conflicting one")
		c2 := commitFile(t, dir, "g.txt", "g\n", "clean two")
		c3 := commitFile(t, dir, "f.txt", "source again\n", "conflicting three")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "main\n", "main change")

		res, err := b.CherryPick(dir, []string{c1, c2, c3}, shared.CherryPickOptions{})
		opIs(t, "pick", res, err, false, []string{"f.txt"}, shared.RepoOperationStateCherryPick)
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "resolved one\n"}))
		next, err := b.ContinueOperation(dir, shared.ContinueOptions{Message: "one, edited"})
		// c2 applies cleanly, c3 conflicts again.
		opIs(t, "continue", next, err, false, []string{"f.txt"}, shared.RepoOperationStateCherryPick)
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "final\n"}))
		done, err := b.ContinueOperation(dir, shared.ContinueOptions{})
		opIs(t, "done", done, err, true, nil, shared.RepoOperationStateNone)
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"conflicting three", "clean two", "one, edited", "main change", "base"}) || read(t, dir, "f.txt") != "final\n" {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("cherry-picks with noCommit and merge commits with -m 1", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "base")
		git(t, dir, "checkout", "-q", "-b", "feature")
		commitFile(t, dir, "f.txt", "f\n", "feature")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "m.txt", "m\n", "main")
		git(t, dir, "merge", "-q", "--no-ff", "--no-edit", "feature")
		mergeSHA := head(t, dir, "HEAD")
		git(t, dir, "checkout", "-q", "-b", "target", "HEAD~2")
		res, err := b.CherryPick(dir, []string{mergeSHA}, shared.CherryPickOptions{NoCommit: true})
		opIs(t, "pick", res, err, true, nil, "")
		if s := status(t, dir); s != "A  f.txt" {
			t.Errorf("status %q", s)
		}
	})
}

func TestRevert(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	mainline := func(n int) *int { return &n }

	t.Run("reverts a commit and a merge commit with a mainline", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "base")
		change := commitFile(t, dir, "a.txt", "b\n", "change a")
		res, err := b.Revert(dir, change, shared.RevertOptions{})
		opIs(t, "revert", res, err, true, nil, shared.RepoOperationStateNone)
		if read(t, dir, "a.txt") != "a\n" || subjects(t, dir, "HEAD")[0] != `Revert "change a"` {
			t.Error("revert result")
		}
		git(t, dir, "checkout", "-q", "-b", "feature")
		commitFile(t, dir, "f.txt", "f\n", "feature")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "m.txt", "m\n", "main")
		git(t, dir, "merge", "-q", "--no-ff", "--no-edit", "feature")
		mergeSHA := head(t, dir, "HEAD")
		_, err = b.Revert(dir, mergeSHA, shared.RevertOptions{})
		expectCode(t, err, shared.CodeGitFailed)
		merged, err := b.Revert(dir, mergeSHA, shared.RevertOptions{Mainline: mainline(1)})
		opIs(t, "revert merge", merged, err, true, nil, "")
		if exists(dir, "f.txt") || !exists(dir, "m.txt") {
			t.Error("merge revert result")
		}
		_, err = b.Revert(dir, mergeSHA, shared.RevertOptions{Mainline: mainline(0)})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("stops on conflicts with a revert label", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "v1\n", "v1")
		v2 := commitFile(t, dir, "f.txt", "v2\n", "v2")
		commitFile(t, dir, "f.txt", "v3\n", "v3")
		res, err := b.Revert(dir, v2, shared.RevertOptions{})
		opIs(t, "revert", res, err, false, []string{"f.txt"}, shared.RepoOperationStateRevert)
		v, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		n := len(v.TheirsLabel) - len("revert of ")
		if n < 0 || n > len(v2) || v.TheirsLabel != "revert of "+v2[:n] {
			t.Errorf("label %q", v.TheirsLabel)
		}
		must(t, b.AbortOperation(dir))
		if status(t, dir) != "" {
			t.Error("not aborted")
		}
	})
}

func TestContinueAndSkipGuards(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("rejects continue and skip without an operation", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		_, err := b.ContinueOperation(dir, shared.ContinueOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.SkipOperation(dir)
		expectCode(t, err, shared.CodeInvalidArgument)
	})
}
