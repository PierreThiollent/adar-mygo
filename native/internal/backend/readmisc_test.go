package backend

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// cleanup.test.ts, diff-encoding.test.ts and workReview.test.ts.

func TestBranchCleanup(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("tells merged branches from gone ones, and counts the commits only a gone branch has", func(t *testing.T) {
		_, repo, _ := cloneSetup(t)
		// merged: in main and pushed; squashed: its work went in as another commit; gone-empty: deleted on origin, nothing of its own.
		git(t, repo, "checkout", "-q", "-b", "merged")
		commitFile(t, repo, "a.txt", "a\n", "Add a")
		git(t, repo, "checkout", "-q", "-b", "gone-empty")
		git(t, repo, "checkout", "-q", "main")
		git(t, repo, "merge", "-q", "--ff-only", "merged")
		git(t, repo, "push", "-q", "origin", "main", "merged", "gone-empty")
		git(t, repo, "checkout", "-q", "-b", "squashed")
		commitFile(t, repo, "b.txt", "b\n", "Add b")
		commitFile(t, repo, "c.txt", "c\n", "Add c")
		git(t, repo, "push", "-q", "-u", "origin", "squashed")
		git(t, repo, "branch", "-q", "--set-upstream-to=origin/gone-empty", "gone-empty")
		// Origin deletes squashed and gone-empty after a squash merge on the web; a fetch with prune notices.
		git(t, repo, "push", "-q", "origin", "--delete", "squashed", "gone-empty")
		git(t, repo, "fetch", "-q", "--prune", "origin")
		git(t, repo, "checkout", "-q", "main")

		origin := "origin"
		info, err := b.BranchCleanup(repo, shared.BranchCleanupOptions{Base: "main", Remote: &origin})
		must(t, err)
		if info.Base != "main" || !reflect.DeepEqual(info.BaseRefs, []string{"refs/heads/main", "refs/remotes/origin/main"}) {
			t.Errorf("base %q %q", info.Base, info.BaseRefs)
		}
		by := map[string]shared.LocalCleanupBranch{}
		for _, l := range info.Local {
			by[l.Name] = l
		}
		up := func(l shared.LocalCleanupBranch) string {
			if l.Upstream == nil {
				return ""
			}
			return *l.Upstream
		}
		if m := by["main"]; !m.Merged || !m.IsHead || up(m) != "origin/main" || m.UpstreamGone {
			t.Errorf("main %+v", m)
		}
		if m := by["merged"]; !m.Merged || m.Unique != 0 || m.UpstreamGone || m.Subject != "Add a" {
			t.Errorf("merged %+v", m)
		}
		if g := by["gone-empty"]; !g.Merged || !g.UpstreamGone || up(g) != "origin/gone-empty" {
			t.Errorf("gone-empty %+v", g)
		}
		if s := by["squashed"]; s.Merged || !s.UpstreamGone || s.Unique != 2 || s.SHA != head(t, repo, "squashed") || s.Subject != "Add c" || s.Date <= 0 {
			t.Errorf("squashed %+v", s)
		}
		var remote []string
		for _, r := range info.Remote {
			remote = append(remote, r.Name+":"+map[bool]string{true: "merged", false: "not"}[r.Merged])
		}
		sort.Strings(remote)
		if !reflect.DeepEqual(remote, []string{"main:merged", "merged:merged"}) {
			t.Errorf("remote %q", remote)
		}

		if _, err := b.BranchCleanup(repo, shared.BranchCleanupOptions{Base: "-x", Remote: &origin}); err == nil || !strings.Contains(err.Error(), "Invalid base") {
			t.Errorf("base -x: %v", err)
		}
		bad := "--upload-pack=x"
		if _, err := b.BranchCleanup(repo, shared.BranchCleanupOptions{Base: "main", Remote: &bad}); err == nil || !strings.Contains(err.Error(), "Invalid remote") {
			t.Errorf("remote option: %v", err)
		}
		if none, err := b.BranchCleanup(repo, shared.BranchCleanupOptions{Base: "nope"}); err != nil || len(none.BaseRefs) != 0 {
			t.Errorf("unknown base: %+v, %v", none.BaseRefs, err)
		}
	})
}

func TestBranchOwnCommits(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("counts the commits of a branch that are in no other branch, here or on the remote", func(t *testing.T) {
		_, repo, _ := cloneSetup(t)
		own := func(name string) int {
			t.Helper()
			n, err := b.BranchOwnCommits(repo, name)
			must(t, err)
			return n
		}
		// merged-there: merged into main on origin and deleted there, while the local main was never pulled.
		git(t, repo, "checkout", "-q", "-b", "merged-there")
		commitFile(t, repo, "a.txt", "a\n", "Add a")
		git(t, repo, "push", "-q", "-u", "origin", "merged-there")
		git(t, repo, "push", "-q", "origin", "merged-there:main")
		git(t, repo, "push", "-q", "origin", "--delete", "merged-there")
		git(t, repo, "fetch", "-q", "--prune", "origin")
		git(t, repo, "checkout", "-q", "main")
		// Git compares it with HEAD, a main that is behind, and refuses; yet origin/main has every commit of it.
		if out, err := gitMayFail(repo, []string{"branch", "-d", "merged-there"}, gitOpts{}); err == nil || !strings.Contains(out, "not fully merged") {
			t.Fatalf("git branch -d: %v %s", err, out)
		}
		if n := own("merged-there"); n != 0 {
			t.Errorf("merged-there: %d", n)
		}

		// local-only: two commits nothing else has. pushed: the same on the remote, as its own upstream.
		git(t, repo, "checkout", "-q", "-b", "local-only")
		commitFile(t, repo, "b.txt", "b\n", "Add b")
		commitFile(t, repo, "c.txt", "c\n", "Add c")
		git(t, repo, "checkout", "-q", "-b", "pushed", "main")
		commitFile(t, repo, "d.txt", "d\n", "Add d")
		git(t, repo, "push", "-q", "-u", "origin", "pushed")
		git(t, repo, "checkout", "-q", "main")
		if n := own("local-only"); n != 2 {
			t.Errorf("local-only: %d", n)
		}
		if n := own("pushed"); n != 0 {
			t.Errorf("pushed: %d", n)
		}

		// Another local branch at the same commits keeps them; a tag does not count as a branch.
		git(t, repo, "branch", "copy", "local-only")
		if n := own("local-only"); n != 0 {
			t.Errorf("with a copy: %d", n)
		}
		git(t, repo, "branch", "-D", "copy")
		git(t, repo, "tag", "v-local", "local-only")
		if n := own("local-only"); n != 2 {
			t.Errorf("with a tag: %d", n)
		}

		if _, err := b.BranchOwnCommits(repo, "-D"); err == nil || !strings.Contains(err.Error(), "Invalid branch name") {
			t.Errorf("-D: %v", err)
		}
		if _, err := b.BranchOwnCommits(repo, "nope"); err == nil || !strings.Contains(err.Error(), "Could not count") {
			t.Errorf("nope: %v", err)
		}
	})
}

// blob is the bytes of git show <rev> (index ":f", "HEAD:f"…).
func blob(t *testing.T, repo, rev string) string {
	t.Helper()
	out, err := exec.Command(gitExe(), "-C", repo, "show", rev).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func rawDiff(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := exec.Command(gitExe(), append([]string{"-C", repo, "diff"}, args...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

const latin1Line = "greeting=caf\xe9\n"

func TestDiffsOfNonUTF8Text(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	const lines4 = "line1\nline2\nline3\nline4\n"

	t.Run("flags the diff as encodingLossy so no partial patch can be built (stage, unstage, discard)", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "f.properties", lines4)
		commitAll(t, repo, "ascii")
		write(t, repo, "f.properties", lines4+latin1Line)

		unstaged, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "f.properties"}, shared.DiffOptions{})
		must(t, err)
		if unstaged.Status != shared.FileStatusModified || unstaged.Binary || !unstaged.EncodingLossy || len(unstaged.Hunks) != 1 {
			t.Errorf("unstaged %+v", unstaged)
		}
		if shared.SupportsPartialPatch(unstaged, shared.PatchModeStage) || shared.SupportsPartialPatch(unstaged, shared.PatchModeDiscard) {
			t.Error("a lossy diff supports partial patches")
		}
		if p, ok := shared.BuildPartialPatch(unstaged, []shared.HunkSelection{{HunkIndex: 0}}, shared.PatchModeStage); ok {
			t.Errorf("patch %q", p)
		}

		// Staged (HEAD → index) and commit diffs carry the flag too.
		git(t, repo, "add", "f.properties")
		staged, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffStaged, Path: "f.properties"}, shared.DiffOptions{})
		must(t, err)
		if !staged.EncodingLossy {
			t.Error("staged diff not lossy")
		}
		sha := commitAll(t, repo, "latin1 line")
		commit, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffCommit, SHA: sha, Path: "f.properties"}, shared.DiffOptions{})
		if err != nil || !commit.EncodingLossy {
			t.Errorf("commit diff: %+v, %v", commit, err)
		}
	})

	t.Run("leaves UTF-8 diffs (including a genuine U+FFFD character) alone", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "u.txt", "a\nb\n")
		commitAll(t, repo, "base")
		const content = "a\nb\ncafé \xef\xbf\xbd\n"
		write(t, repo, "u.txt", content)
		d, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "u.txt"}, shared.DiffOptions{})
		must(t, err)
		if d.EncodingLossy {
			t.Error("a UTF-8 diff is lossy")
		}
		patch, ok := shared.BuildPartialPatch(d, []shared.HunkSelection{{HunkIndex: 0}}, shared.PatchModeStage)
		if !ok {
			t.Fatal("no patch")
		}
		// ApplyPatch's own guard lets it through: every version of the file is valid UTF-8.
		must(t, b.ApplyPatch(repo, patch, shared.PatchApplyOptionsOf(shared.PatchModeStage)))
		if got := blob(t, repo, ":u.txt"); got != content {
			t.Errorf("index %q", got)
		}
	})

	t.Run("applyPatch refuses a patch decoded from non-UTF-8 text instead of writing U+FFFD bytes", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "f.properties", lines4)
		commitAll(t, repo, "ascii")
		write(t, repo, "f.properties", lines4+latin1Line)

		// What an older window (or any caller) would build: git's diff decoded as UTF-8.
		lossy := strings.ToValidUTF8(rawDiff(t, repo, "--", "f.properties"), "\xef\xbf\xbd")
		if !strings.Contains(lossy, "caf\xef\xbf\xbd") {
			t.Fatalf("diff %q", lossy)
		}
		expectCode(t, b.ApplyPatch(repo, lossy, shared.PatchApplyOptions{Cached: true}), shared.CodeInvalidArgument)
		if got := blob(t, repo, ":f.properties"); got != lines4 {
			t.Errorf("index %q", got)
		}

		// Unstage direction: HEAD holds the Latin-1 bytes, the index a UTF-8 rewrite.
		git(t, repo, "add", "f.properties")
		commitAll(t, repo, "latin1")
		const rewritten = lines4 + "greeting=café\n"
		write(t, repo, "f.properties", rewritten)
		git(t, repo, "add", "f.properties")
		stagedLossy := strings.ToValidUTF8(rawDiff(t, repo, "--cached", "--", "f.properties"), "\xef\xbf\xbd")
		expectCode(t, b.ApplyPatch(repo, stagedLossy, shared.PatchApplyOptions{Cached: true, Reverse: true}), shared.CodeInvalidArgument)
		if got := blob(t, repo, ":f.properties"); got != rewritten {
			t.Errorf("index %q", got)
		}
		if got := read(t, repo, "f.properties"); got != rewritten {
			t.Errorf("worktree %q", got)
		}
	})

	t.Run("also checks the old path of a staged rename (only HEAD holds the non-UTF-8 bytes)", func(t *testing.T) {
		repo := initTestRepo(t)
		const five = "line1\nline2\nline3\nline4\nline5\n"
		write(t, repo, "old.properties", five+latin1Line)
		commitAll(t, repo, "latin1")
		git(t, repo, "mv", "old.properties", "new.properties")
		write(t, repo, "new.properties", five+"greeting=café\n")
		git(t, repo, "add", "new.properties")
		staged, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffStaged, Path: "new.properties"}, shared.DiffOptions{})
		if err != nil || staged.Status != shared.FileStatusRenamed || !staged.EncodingLossy {
			t.Errorf("staged %+v, %v", staged, err)
		}
		lossy := strings.ToValidUTF8(rawDiff(t, repo, "--cached", "-M", "--", "old.properties", "new.properties"), "\xef\xbf\xbd")
		if !strings.Contains(lossy, "rename from old.properties") {
			t.Fatalf("diff %q", lossy)
		}
		expectCode(t, b.ApplyPatch(repo, lossy, shared.PatchApplyOptions{Cached: true, Reverse: true}), shared.CodeInvalidArgument)
		if got := strings.TrimSpace(git(t, repo, "status", "--porcelain")); got != "R  old.properties -> new.properties" {
			t.Errorf("status %q", got)
		}
	})
}

func pathsOf(files []shared.FileChange) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	sort.Strings(out)
	return out
}

func TestReviewingAnAgentsWork(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	setup := func(t *testing.T) (repo, wt string) {
		repo = initRepo(t)
		commitFile(t, repo, "a.txt", "one\n", "first")
		commitFile(t, repo, "gone.txt", "bye\n", "second")
		wt = filepath.Join(tempDir(t), "agent")
		git(t, repo, "worktree", "add", "-q", "-b", "claude/feature", wt)
		return repo, wt
	}
	prepare := func(t *testing.T, dir string, since *shared.WorkReviewSince) shared.WorkReviewRange {
		t.Helper()
		r, err := b.PrepareWorkReview(dir, shared.WorkReviewOptions{Since: since})
		must(t, err)
		return r
	}
	compare := func(t *testing.T, dir, from, to string) []shared.FileChange {
		t.Helper()
		files, err := b.CompareFiles(dir, from, to)
		must(t, err)
		return files
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}

	t.Run("counts the files of git status --porcelain -z", func(t *testing.T) {
		if n := CountStatus(" M a.txt\x00?? b c.txt\x00R  new.txt\x00old.txt\x00A  d.txt\x00"); n != 4 {
			t.Errorf("got %d", n)
		}
		if n := CountStatus(""); n != 0 {
			t.Errorf("empty: %d", n)
		}
	})

	t.Run("takes the commits and every change not committed, leaving the index and branches alone", func(t *testing.T) {
		repo, wt := setup(t)
		main := head(t, repo, "HEAD")
		commitFile(t, wt, "b.txt", "b\n", "Add b")
		write(t, wt, "a.txt", "one\ntwo\n")
		write(t, wt, "staged.txt", "staged\n")
		git(t, wt, "add", "staged.txt")
		must(t, os.Remove(filepath.Join(wt, "gone.txt")))
		write(t, wt, "u.txt", "untracked\n")
		write(t, wt, ".gitignore", "build/\n")
		write(t, wt, "build/out.js", "ignored\n")

		indexFile := filepath.Join(wt, strings.TrimSpace(git(t, wt, "rev-parse", "--git-path", "index")))
		if filepath.IsAbs(strings.TrimSpace(git(t, wt, "rev-parse", "--git-path", "index"))) {
			indexFile = strings.TrimSpace(git(t, wt, "rev-parse", "--git-path", "index"))
		}
		indexBefore, _ := os.ReadFile(indexFile)
		statusBefore := status(t, wt)
		refsBefore := git(t, repo, "for-each-ref")

		r := prepare(t, wt, nil)
		if deref(r.Branch) != "claude/feature" || deref(r.BaseRef) != "main" || r.Base != main || r.Tip != head(t, wt, "HEAD") ||
			r.Uncommitted != 5 || r.UncommittedLeftOut != 0 || r.Since != nil || r.SinceState != shared.ReviewRangeSinceStateNone {
			t.Errorf("got %+v", r)
		}
		if typ := strings.TrimSpace(git(t, wt, "cat-file", "-t", r.Head)); typ != "tree" {
			t.Errorf("head is a %s", typ)
		}
		if got := pathsOf(compare(t, wt, r.Base, r.Head)); !reflect.DeepEqual(got, []string{".gitignore", "a.txt", "b.txt", "gone.txt", "staged.txt", "u.txt"}) {
			t.Errorf("files %q", got)
		}
		if after, _ := os.ReadFile(indexFile); !bytes.Equal(after, indexBefore) {
			t.Error("the index changed")
		}
		if status(t, wt) != statusBefore || git(t, repo, "for-each-ref") != refsBefore {
			t.Error("status or refs changed")
		}
		// The same files, the same snapshot.
		if again := prepare(t, wt, nil); again.Head != r.Head {
			t.Errorf("another snapshot: %s != %s", again.Head, r.Head)
		}
	})

	t.Run("says how the work moved on since the version reviewed", func(t *testing.T) {
		_, wt := setup(t)
		commitFile(t, wt, "b.txt", "b\n", "Add b")
		write(t, wt, "a.txt", "one\ntwo\n")
		first := prepare(t, wt, nil)
		mark := &shared.WorkReviewSince{Head: first.Head, Tip: first.Tip}

		if r := prepare(t, wt, mark); deref(r.Since) != first.Head || r.SinceState != shared.ReviewRangeSinceStateAncestor || r.SinceCommits != 0 {
			t.Errorf("unchanged: %+v", r)
		}

		// The agent commits what was reviewed: nothing to see again.
		git(t, wt, "commit", "-qam", "Two")
		committed := prepare(t, wt, mark)
		if committed.Head != head(t, wt, "HEAD") || committed.Uncommitted != 0 || committed.SinceState != shared.ReviewRangeSinceStateAncestor || committed.SinceCommits != 1 || committed.OnlyMerges {
			t.Errorf("committed: %+v", committed)
		}
		if files := compare(t, wt, mark.Head, committed.Head); len(files) != 0 {
			t.Errorf("changes since: %q", pathsOf(files))
		}

		// Then goes on: only that file changed since.
		write(t, wt, "b.txt", "b\nmore\n")
		more := prepare(t, wt, mark)
		if got := pathsOf(compare(t, wt, mark.Head, more.Head)); !reflect.DeepEqual(got, []string{"b.txt"}) {
			t.Errorf("more: %q", got)
		}

		// Amended: the commit reviewed is no longer in the branch.
		later := &shared.WorkReviewSince{Head: committed.Head, Tip: committed.Tip}
		git(t, wt, "commit", "-qa", "--amend", "-m", "Two, amended")
		if s := prepare(t, wt, later).SinceState; s != shared.ReviewRangeSinceStateRewritten {
			t.Errorf("amended: %s", s)
		}
		zero := strings.Repeat("0", 40)
		if s := prepare(t, wt, &shared.WorkReviewSince{Head: zero, Tip: zero}).SinceState; s != shared.ReviewRangeSinceStateMissing {
			t.Errorf("missing: %s", s)
		}
		if _, err := b.PrepareWorkReview(wt, shared.WorkReviewOptions{Since: &shared.WorkReviewSince{Head: "HEAD", Tip: "HEAD"}}); err == nil || !strings.Contains(err.Error(), "Invalid commit") {
			t.Errorf("HEAD: %v", err)
		}
	})

	t.Run("on the base branch itself, shows only what is not committed", func(t *testing.T) {
		repo, _ := setup(t)
		write(t, repo, "a.txt", "changed\n")
		r := prepare(t, repo, nil)
		if deref(r.Branch) != "main" || r.BaseRef != nil || r.Base != head(t, repo, "HEAD") || r.Tip != head(t, repo, "HEAD") || r.Uncommitted != 1 {
			t.Errorf("got %+v", r)
		}
		if got := pathsOf(compare(t, repo, r.Base, r.Head)); !slices.Equal(got, []string{"a.txt"}) {
			t.Errorf("files %q", got)
		}
	})
}
