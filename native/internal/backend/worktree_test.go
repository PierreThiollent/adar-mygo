package backend

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// worktree.test.ts: status, diffs (every target kind), file content and stash details.

func TestStatus(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	fc := func(path string, st shared.FileStatusCode) shared.FileChange {
		return shared.FileChange{Path: path, Status: st}
	}

	t.Run("reports staged, unstaged, untracked and renamed files", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "keep.txt", "k\n")
		write(t, repo, "old name.txt", "rename me\n")
		write(t, repo, "mod.txt", "m\n")
		write(t, repo, "del.txt", "d\n")
		commitAll(t, repo, "base")
		git(t, repo, "mv", "old name.txt", "new name.txt")
		write(t, repo, "mod.txt", "m2\n")
		git(t, repo, "add", "mod.txt")
		write(t, repo, "mod.txt", "m3\n")
		write(t, repo, "keep.txt", "k2\n")
		write(t, repo, "dir/untracked file.txt", "u\n")
		git(t, repo, "rm", "-q", "del.txt")

		st, err := b.Status(repo)
		must(t, err)
		if st.Branch == nil || *st.Branch != "main" || st.Upstream != nil || len(st.Conflicted) != 0 {
			t.Errorf("got %+v", st)
		}
		same := func(what string, got, want []shared.FileChange) {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %+v", what, got)
			}
		}
		same("staged", st.Staged, []shared.FileChange{fc("del.txt", shared.FileStatusDeleted), fc("mod.txt", shared.FileStatusModified), {Path: "new name.txt", OldPath: "old name.txt", Status: shared.FileStatusRenamed}})
		same("unstaged", st.Unstaged, []shared.FileChange{fc("keep.txt", shared.FileStatusModified), fc("mod.txt", shared.FileStatusModified), fc("dir/untracked file.txt", shared.FileStatusUntracked)})
	})

	t.Run("reports conflicts only in conflicted[] and the merge state", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "c.txt", "base\n")
		commitAll(t, repo, "base")
		git(t, repo, "checkout", "-q", "-b", "other")
		write(t, repo, "c.txt", "theirs\n")
		commitAll(t, repo, "theirs")
		git(t, repo, "checkout", "-q", "main")
		write(t, repo, "c.txt", "ours\n")
		commitAll(t, repo, "ours")
		gitMayFail(repo, []string{"merge", "other"}, gitOpts{})

		st, err := b.Status(repo)
		must(t, err)
		if !reflect.DeepEqual(st.Conflicted, []shared.ConflictFile{{Path: "c.txt", Kind: shared.ConflictBothModified}}) {
			t.Errorf("conflicted %+v", st.Conflicted)
		}
		for _, f := range append(append([]shared.FileChange{}, st.Staged...), st.Unstaged...) {
			if f.Path == "c.txt" {
				t.Error("c.txt is also staged or unstaged")
			}
		}
		if info, err := b.RepoInfo(repo); err != nil || info.State != shared.RepoOperationStateMerge {
			t.Errorf("state %q, %v", info.State, err)
		}
		d, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "c.txt"}, shared.DiffOptions{})
		if err != nil || d.Status != shared.FileStatusConflicted || len(d.Hunks) == 0 ||
			!slices.ContainsFunc(d.Hunks[0].Lines, func(l shared.DiffLine) bool { return strings.HasPrefix(l.Content, "<<<<<<<") }) {
			t.Errorf("diff %+v, %v", d, err)
		}
	})

	t.Run("works on an unborn branch and reports ahead/behind", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "a.txt", "a\n")
		git(t, repo, "add", "a.txt")
		st, err := b.Status(repo)
		if err != nil || st.Branch == nil || *st.Branch != "main" || !reflect.DeepEqual(st.Staged, []shared.FileChange{fc("a.txt", shared.FileStatusAdded)}) {
			t.Errorf("unborn %+v, %v", st, err)
		}
		commitAll(t, repo, "first")
		git(t, repo, "branch", "up")
		git(t, repo, "branch", "--set-upstream-to=up")
		commitAll(t, repo, "second")
		st2, err := b.Status(repo)
		if err != nil || st2.Upstream == nil || *st2.Upstream != "up" || st2.Ahead != 1 || st2.Behind != 0 {
			t.Errorf("tracking %+v, %v", st2, err)
		}
	})
}

func TestDiff(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	repo := initTestRepo(t)
	write(t, repo, "a.txt", "one\ntwo\nthree\n")
	write(t, repo, "ws.txt", "alpha beta\n")
	write(t, repo, "img.png", png1x1)
	write(t, repo, "tail.txt", "no newline")
	write(t, repo, "move me.txt", "content that is long enough to be detected as a rename\nline 2\nline 3\n")
	root := commitAll(t, repo, "root")
	write(t, repo, "a.txt", "one\nTWO\nthree\nfour\n")
	write(t, repo, "tail.txt", "no newline, changed")
	second := commitAll(t, repo, "second")

	diff := func(t *testing.T, target shared.DiffTarget, opts shared.DiffOptions) shared.FileDiff {
		t.Helper()
		d, err := b.Diff(repo, target, opts)
		must(t, err)
		return d
	}
	unstaged := func(path string) shared.DiffTarget { return shared.DiffTarget{Kind: shared.DiffUnstaged, Path: path} }
	staged := func(path string) shared.DiffTarget { return shared.DiffTarget{Kind: shared.DiffStaged, Path: path} }
	commit := func(sha, path string) shared.DiffTarget {
		return shared.DiffTarget{Kind: shared.DiffCommit, SHA: sha, Path: path}
	}
	counts := func(t *testing.T, d shared.FileDiff, st shared.FileStatusCode, add, del int) {
		t.Helper()
		if d.Status != st || d.Additions != add || d.Deletions != del {
			t.Errorf("got %s +%d -%d, want %s +%d -%d", d.Status, d.Additions, d.Deletions, st, add, del)
		}
	}

	t.Run("diffs unstaged changes", func(t *testing.T) {
		write(t, repo, "a.txt", "one\nTWO\nthree\nfour\nfive\n")
		d := diff(t, unstaged("a.txt"), shared.DiffOptions{})
		counts(t, d, shared.FileStatusModified, 1, 0)
		if d.Path != "a.txt" || d.Binary || d.IsImage || len(d.Hunks) != 1 {
			t.Fatalf("got %+v", d)
		}
		var added []shared.DiffLine
		for _, l := range d.Hunks[0].Lines {
			if l.Type == shared.DiffLineAdd {
				added = append(added, l)
			}
		}
		five := 5
		if !reflect.DeepEqual(added, []shared.DiffLine{{Type: shared.DiffLineAdd, Content: "five", NewLine: &five}}) {
			t.Errorf("added %+v", added)
		}
		zero := 0
		if ctx0 := diff(t, unstaged("a.txt"), shared.DiffOptions{Context: &zero}); len(ctx0.Hunks) == 0 || len(ctx0.Hunks[0].Lines) != 1 {
			t.Errorf("no context: %+v", ctx0.Hunks)
		}
		git(t, repo, "checkout", "--", "a.txt")
		if none := diff(t, unstaged("a.txt"), shared.DiffOptions{}); none.Path != "a.txt" || len(none.Hunks) != 0 || none.Additions != 0 || none.Deletions != 0 {
			t.Errorf("no change: %+v", none)
		}
	})

	t.Run("diffs untracked files as all-added", func(t *testing.T) {
		write(t, repo, "new dir/fresh.txt", "x\ny\n")
		d := diff(t, unstaged("new dir/fresh.txt"), shared.DiffOptions{})
		counts(t, d, shared.FileStatusUntracked, 2, 0)
		if len(d.Hunks) == 0 || len(d.Hunks[0].Lines) != 2 || d.Hunks[0].Lines[0].Content != "x" || d.Hunks[0].Lines[1].Type != shared.DiffLineAdd {
			t.Errorf("lines %+v", d.Hunks)
		}
		write(t, repo, "empty.txt", "")
		if e := diff(t, unstaged("empty.txt"), shared.DiffOptions{}); e.Status != shared.FileStatusUntracked || len(e.Hunks) != 0 {
			t.Errorf("empty %+v", e)
		}
	})

	t.Run("diffs staged changes, including renames", func(t *testing.T) {
		write(t, repo, "ws.txt", "alpha   beta\n")
		git(t, repo, "add", "ws.txt")
		counts(t, diff(t, staged("ws.txt"), shared.DiffOptions{}), shared.FileStatusModified, 1, 1)
		if w := diff(t, staged("ws.txt"), shared.DiffOptions{IgnoreWhitespace: true}); len(w.Hunks) != 0 {
			t.Errorf("ignoring whitespace: %+v", w.Hunks)
		}
		git(t, repo, "mv", "move me.txt", "moved.txt")
		if r := diff(t, staged("moved.txt"), shared.DiffOptions{}); r.Path != "moved.txt" || r.OldPath != "move me.txt" || r.Status != shared.FileStatusRenamed {
			t.Errorf("rename %+v", r)
		}
		git(t, repo, "reset", "-q", "--hard")
	})

	t.Run("diffs commits (root via diff-tree, others vs first parent)", func(t *testing.T) {
		counts(t, diff(t, commit(root, "a.txt"), shared.DiffOptions{}), shared.FileStatusAdded, 3, 0)
		counts(t, diff(t, commit(second, "a.txt"), shared.DiffOptions{}), shared.FileStatusModified, 2, 1)
		tail := diff(t, commit(second, "tail.txt"), shared.DiffOptions{})
		if len(tail.Hunks) == 0 {
			t.Fatal("no hunk")
		}
		for _, l := range tail.Hunks[0].Lines {
			if l.Type == shared.DiffLineDel && (l.Content != "no newline" || !l.NoNewline) || l.Type == shared.DiffLineAdd && (l.Content != "no newline, changed" || !l.NoNewline) {
				t.Errorf("line %+v", l)
			}
		}
		img := diff(t, commit(root, "img.png"), shared.DiffOptions{})
		if !img.Binary || !img.IsImage || img.Status != shared.FileStatusAdded || len(img.Hunks) != 0 {
			t.Errorf("image %+v", img)
		}
		_, err := b.Diff(repo, commit(strings.Repeat("f", 40), "a.txt"), shared.DiffOptions{})
		expectCode(t, err, shared.CodeNotFound)
	})

	t.Run("diffs commit renames when oldPath is given", func(t *testing.T) {
		git(t, repo, "mv", "move me.txt", "renamed.txt")
		sha := commitAll(t, repo, "rename")
		d := diff(t, shared.DiffTarget{Kind: shared.DiffCommit, SHA: sha, Path: "renamed.txt", OldPath: "move me.txt"}, shared.DiffOptions{})
		if d.Path != "renamed.txt" || d.OldPath != "move me.txt" || d.Status != shared.FileStatusRenamed || len(d.Hunks) != 0 {
			t.Errorf("got %+v", d)
		}
	})

	t.Run("diffs merge commits against their first parent", func(t *testing.T) {
		git(t, repo, "checkout", "-q", "-b", "side-diff")
		write(t, repo, "side.txt", "side 1\nside 2\n")
		commitAll(t, repo, "side")
		git(t, repo, "checkout", "-q", "main")
		write(t, repo, "main-only.txt", "main\n")
		commitAll(t, repo, "main only")
		git(t, repo, "merge", "-q", "--no-ff", "-m", "merge side", "side-diff")
		merge := head(t, repo, "HEAD")
		counts(t, diff(t, commit(merge, "side.txt"), shared.DiffOptions{}), shared.FileStatusAdded, 2, 0)
		// A file that only changed on the first-parent side is not part of the merge's diff.
		if none := diff(t, commit(merge, "main-only.txt"), shared.DiffOptions{}); len(none.Hunks) != 0 {
			t.Errorf("main-only %+v", none.Hunks)
		}
		_, err := b.Diff(repo, commit("--output=/tmp/x", "a.txt"), shared.DiffOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("diffs arbitrary revisions", func(t *testing.T) {
		counts(t, diff(t, shared.DiffTarget{Kind: shared.DiffCompare, From: root, To: second, Path: "a.txt"}, shared.DiffOptions{}), shared.FileStatusModified, 2, 1)
	})

	t.Run("diffs mode-only changes", func(t *testing.T) {
		git(t, repo, "update-index", "--chmod=+x", "ws.txt")
		d := diff(t, staged("ws.txt"), shared.DiffOptions{})
		if d.OldMode != "100644" || d.NewMode != "100755" || len(d.Hunks) != 0 || d.Additions != 0 || d.Deletions != 0 {
			t.Errorf("got %+v", d)
		}
		git(t, repo, "update-index", "--chmod=-x", "ws.txt")
	})

	t.Run("diffs stashes, including untracked files from the third parent", func(t *testing.T) {
		write(t, repo, "a.txt", "stashed change\n")
		write(t, repo, "stash-new.txt", "brand new\n")
		git(t, repo, "stash", "push", "-q", "-u", "-m", "with untracked")
		idx := func(i int) *int { return &i }
		stash := func(i int, path string) shared.DiffTarget {
			return shared.DiffTarget{Kind: shared.DiffStash, Index: idx(i), Path: path}
		}
		tracked := diff(t, stash(0, "a.txt"), shared.DiffOptions{})
		if tracked.Path != "a.txt" || tracked.Status != shared.FileStatusModified || tracked.Additions != 1 {
			t.Errorf("tracked %+v", tracked)
		}
		untracked := diff(t, stash(0, "stash-new.txt"), shared.DiffOptions{})
		counts(t, untracked, shared.FileStatusUntracked, 1, 0)
		if len(untracked.Hunks) == 0 || untracked.Hunks[0].Lines[0].Type != shared.DiffLineAdd || untracked.Hunks[0].Lines[0].Content != "brand new" {
			t.Errorf("untracked lines %+v", untracked.Hunks)
		}
		details, err := b.StashDetails(repo, 0)
		must(t, err)
		n := func(v int) *int { return &v }
		want := []shared.FileChange{
			{Path: "a.txt", Status: shared.FileStatusModified, Additions: n(1), Deletions: n(4)},
			{Path: "stash-new.txt", Status: shared.FileStatusUntracked, Additions: n(1), Deletions: n(0)},
		}
		if !reflect.DeepEqual(details.Files, want) || details.Additions != 2 || len(details.Commit.Parents) != 3 {
			t.Errorf("details %+v", details)
		}
		_, err = b.StashDetails(repo, 5)
		expectCode(t, err, shared.CodeNotFound)
		_, err = b.Diff(repo, stash(9, "a.txt"), shared.DiffOptions{})
		expectCode(t, err, shared.CodeNotFound)
		git(t, repo, "stash", "drop", "-q")
	})

	t.Run("keeps CR out of content for CRLF files", func(t *testing.T) {
		write(t, repo, "crlf.txt", "a\r\nb\r\n")
		d := diff(t, unstaged("crlf.txt"), shared.DiffOptions{})
		if len(d.Hunks) == 0 {
			t.Fatal("no hunk")
		}
		var contents []string
		for _, l := range d.Hunks[0].Lines {
			contents = append(contents, l.Content)
			if !l.CRLF {
				t.Errorf("%q: no CRLF", l.Content)
			}
		}
		if !reflect.DeepEqual(contents, []string{"a", "b"}) {
			t.Errorf("contents %q", contents)
		}
	})

	t.Run("marks huge diffs as tooLarge without hunks", func(t *testing.T) {
		var sb strings.Builder
		for i := range 25_000 {
			sb.WriteString("line " + itoa(int64(i)) + "\n")
		}
		write(t, repo, "big.txt", sb.String())
		d := diff(t, unstaged("big.txt"), shared.DiffOptions{})
		if !d.TooLarge || len(d.Hunks) != 0 || d.Additions != 25_000 {
			t.Errorf("tooLarge %v, %d hunks, +%d", d.TooLarge, len(d.Hunks), d.Additions)
		}
	})

	t.Run("validates targets", func(t *testing.T) {
		_, err := b.Diff(repo, unstaged("../outside.txt"), shared.DiffOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.Diff(repo, shared.DiffTarget{Kind: shared.DiffCompare, From: "--output=x", To: "HEAD", Path: "a.txt"}, shared.DiffOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("works for staged files on an unborn branch", func(t *testing.T) {
		empty := initTestRepo(t)
		write(t, empty, "first.txt", "hello\n")
		git(t, empty, "add", "first.txt")
		d, err := b.Diff(empty, staged("first.txt"), shared.DiffOptions{})
		if err != nil || d.Path != "first.txt" || d.Status != shared.FileStatusAdded || d.Additions != 1 {
			t.Errorf("got %+v, %v", d, err)
		}
	})
}

func TestFileContent(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	repo := initTestRepo(t)
	write(t, repo, "f.txt", "v1\n")
	write(t, repo, "img.png", png1x1)
	commitAll(t, repo, "v1")
	write(t, repo, "f.txt", "v2\n")
	commitAll(t, repo, "v2")
	write(t, repo, "f.txt", "staged\n")
	git(t, repo, "add", "f.txt")
	write(t, repo, "f.txt", "worktree\n")
	content := func(t *testing.T, path, rev string) shared.FileContent {
		t.Helper()
		c, err := b.FileContent(repo, path, shared.ContentRev(rev))
		must(t, err)
		return c
	}
	text := func(c shared.FileContent) string {
		if c.Text == nil {
			return "<nil>"
		}
		return *c.Text
	}

	t.Run("reads HEAD, older revisions, the index and the worktree", func(t *testing.T) {
		if c := content(t, "f.txt", "HEAD"); !reflect.DeepEqual(c, shared.FileContent{Path: "f.txt", Rev: "HEAD", Exists: true, Text: strp("v2\n"), Size: 3}) {
			t.Errorf("HEAD %+v", c)
		}
		for rev, want := range map[string]string{"HEAD~1": "v1\n", "INDEX": "staged\n", "WORKTREE": "worktree\n"} {
			if got := text(content(t, "f.txt", rev)); got != want {
				t.Errorf("%s: %q", rev, got)
			}
		}
	})

	t.Run("returns base64 for binary files", func(t *testing.T) {
		h := content(t, "img.png", "HEAD")
		if !h.Exists || !h.Binary || h.Size != int64(len(png1x1)) || h.Base64 == nil {
			t.Fatalf("got %+v", h)
		}
		if raw, err := base64.StdEncoding.DecodeString(*h.Base64); err != nil || string(raw) != png1x1 {
			t.Errorf("bytes differ: %v", err)
		}
		if wt := content(t, "img.png", "WORKTREE"); wt.Base64 == nil || *wt.Base64 != *h.Base64 {
			t.Errorf("worktree %+v", wt)
		}
	})

	t.Run("reports missing files and rejects traversal", func(t *testing.T) {
		for _, c := range [][2]string{{"nope.txt", "HEAD"}, {"nope.txt", "INDEX"}, {"nope.txt", "WORKTREE"}, {"f.txt", "HEAD~10"}} {
			if got := content(t, c[0], c[1]); got.Exists {
				t.Errorf("%v exists", c)
			}
		}
		for _, p := range []string{"../../etc/passwd", "/etc/passwd"} {
			_, err := b.FileContent(repo, p, "WORKTREE")
			expectCode(t, err, shared.CodeInvalidArgument)
		}
	})

	t.Run("never follows worktree symlinks", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows stores the link target with backslashes")
		}
		must(t, os.Symlink("/etc/hosts", filepath.Join(repo, "link-out")))
		if c := content(t, "link-out", "WORKTREE"); !c.Exists || c.Binary || text(c) != "/etc/hosts" {
			t.Errorf("got %+v", c)
		}
	})
}

func TestPartialPatchesOfCRLFFiles(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("stages, unstages and discards single lines byte-exactly", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "crlf.txt", "l1\r\nl2\r\nl3\r\nl4\r\nl5\r\nl6\r\n")
		commitAll(t, repo, "crlf file")
		write(t, repo, "crlf.txt", "l1\r\nL2 changed\r\nl3\r\nl4\r\nL5 changed\r\nl6\r\n")
		diffOf := func(kind shared.DiffTargetKind) shared.FileDiff {
			t.Helper()
			d, err := b.Diff(repo, shared.DiffTarget{Kind: kind, Path: "crlf.txt"}, shared.DiffOptions{})
			if err != nil || len(d.Hunks) == 0 {
				t.Fatalf("%s diff: %+v, %v", kind, d, err)
			}
			return d
		}
		pair := func(d shared.FileDiff, a, b string) []int {
			lines := d.Hunks[0].Lines
			return []int{slices.IndexFunc(lines, func(l shared.DiffLine) bool { return l.Content == a }), slices.IndexFunc(lines, func(l shared.DiffLine) bool { return l.Content == b })}
		}
		apply := func(d shared.FileDiff, sel []shared.HunkSelection, mode shared.PatchMode) string {
			t.Helper()
			p, ok := shared.BuildPartialPatch(d, sel, mode)
			if !ok {
				t.Fatalf("no %s patch", mode)
			}
			must(t, b.ApplyPatch(repo, p, shared.PatchApplyOptionsOf(mode)))
			return p
		}

		unstaged := diffOf(shared.DiffUnstaged)
		for _, l := range unstaged.Hunks[0].Lines {
			if !l.CRLF || strings.Contains(l.Content, "\r") {
				t.Errorf("line %+v", l)
			}
		}
		if p := apply(unstaged, []shared.HunkSelection{{HunkIndex: 0, LineIndexes: pair(unstaged, "l2", "L2 changed")}}, shared.PatchModeStage); !strings.Contains(p, "L2 changed\r\n") {
			t.Errorf("patch %q", p)
		}
		if got := git(t, repo, "show", ":crlf.txt"); got != "l1\r\nL2 changed\r\nl3\r\nl4\r\nl5\r\nl6\r\n" {
			t.Errorf("index %q", got)
		}

		// Unstage it again from the staged diff.
		staged := diffOf(shared.DiffStaged)
		apply(staged, []shared.HunkSelection{{HunkIndex: 0}}, shared.PatchModeUnstage)
		if got := git(t, repo, "show", ":crlf.txt"); got != "l1\r\nl2\r\nl3\r\nl4\r\nl5\r\nl6\r\n" {
			t.Errorf("index %q", got)
		}

		// Discard only the second change in the working tree.
		again := diffOf(shared.DiffUnstaged)
		apply(again, []shared.HunkSelection{{HunkIndex: 0, LineIndexes: pair(again, "l5", "L5 changed")}}, shared.PatchModeDiscard)
		if got := read(t, repo, "crlf.txt"); got != "l1\r\nL2 changed\r\nl3\r\nl4\r\nl5\r\nl6\r\n" {
			t.Errorf("worktree %q", got)
		}
	})
}

func TestReadOnlyCallsNeverRewriteTheIndex(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("keeps the index untouched for status, diffs and refs even with stale stat info", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "a.txt", "a\n")
		write(t, repo, "b.txt", "b\n")
		commitAll(t, repo, "init")
		write(t, repo, "a.txt", "a changed\n")
		write(t, repo, "new.txt", "new\n")
		// Stale stat info for b.txt: porcelain git diff / git status would refresh and rewrite the index.
		future := time.Now().Add(5 * time.Second)
		must(t, os.Chtimes(filepath.Join(repo, "b.txt"), future, future))
		index := filepath.Join(repo, ".git", "index")
		before, err := os.Stat(index)
		must(t, err)
		b.Status(repo)
		for _, target := range []shared.DiffTarget{
			{Kind: shared.DiffUnstaged, Path: "a.txt"}, {Kind: shared.DiffUnstaged, Path: "b.txt"}, {Kind: shared.DiffUnstaged, Path: "new.txt"}, {Kind: shared.DiffStaged, Path: "a.txt"},
		} {
			b.Diff(repo, target, shared.DiffOptions{})
		}
		b.Refs(repo)
		b.Log(repo, shared.LogOptions{})
		after, err := os.Stat(index)
		must(t, err)
		if !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() || !os.SameFile(before, after) {
			t.Error("the index was rewritten")
		}
		if d, err := b.Diff(repo, shared.DiffTarget{Kind: shared.DiffUnstaged, Path: "b.txt"}, shared.DiffOptions{}); err != nil || len(d.Hunks) != 0 {
			t.Errorf("b.txt %+v, %v", d.Hunks, err)
		}
	})
}

func TestWorktrees(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("parses git worktree list --porcelain", func(t *testing.T) {
		got := ParseWorktreeList("worktree /r\nHEAD aaa\nbranch refs/heads/main\n\nworktree /r-x\nHEAD bbb\ndetached\nlocked on a drive\n\nworktree /gone\nHEAD ccc\nbranch refs/heads/old\nprunable gitdir file points to non-existent location\n")
		want := []ListedWorktree{
			{Path: "/r", SHA: "aaa", Branch: "main"},
			{Path: "/r-x", SHA: "bbb", Locked: true},
			{Path: "/gone", SHA: "ccc", Branch: "old", Prunable: true},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("adds, lists, marks, locks, removes and forgets worktrees", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "a\n", "first")
		git(t, repo, "branch", "feat/x")
		parent := tempDir(t)

		x, err := b.AddWorktree(repo, shared.AddWorktreeOptions{Path: filepath.Join(parent, "repo-x"), Branch: "feat/x"})
		if err != nil || x != filepath.Join(parent, "repo-x") {
			t.Fatalf("add x: %q, %v", x, err)
		}
		y, err := b.AddWorktree(repo, shared.AddWorktreeOptions{Path: filepath.Join(parent, "repo-y"), Branch: "feat/y", From: "main"})
		must(t, err)
		for _, c := range []struct {
			opts shared.AddWorktreeOptions
			want string
		}{
			{shared.AddWorktreeOptions{Path: filepath.Join(parent, "repo-z"), Branch: "feat/x"}, "already checked out"},
			{shared.AddWorktreeOptions{Path: x, Branch: "main"}, "already exists"},
			{shared.AddWorktreeOptions{Path: "relative", Branch: "main"}, "absolute"},
		} {
			if _, err := b.AddWorktree(repo, c.opts); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%+v: %v", c.opts, err)
			}
		}
		write(t, x, "b.txt", "b\n")

		list, err := b.Worktrees(repo)
		must(t, err)
		type row struct {
			name, branch    string
			isMain, current bool
			changes         int
			files           []string
		}
		var rows []row
		for _, w := range list {
			r := row{name: w.Name, isMain: w.IsMain, current: w.IsCurrent, files: w.ChangedFiles}
			if w.Branch != nil {
				r.branch = *w.Branch
			}
			if w.Changes != nil {
				r.changes = *w.Changes
			}
			if len(r.files) == 0 {
				r.files = nil
			}
			rows = append(rows, r)
		}
		if want := []row{{filepath.Base(repo), "main", true, true, 0, nil}, {"repo-x", "feat/x", false, false, 1, []string{"b.txt"}}, {"repo-y", "feat/y", false, false, 0, nil}}; !reflect.DeepEqual(rows, want) {
			t.Errorf("list %+v", rows)
		}
		// From the worktree, the main one is not "current".
		fromX, _ := b.Worktrees(x)
		if i := slices.IndexFunc(fromX, func(w shared.Worktree) bool { return w.IsCurrent }); i < 0 || fromX[i].Name != "repo-x" {
			t.Errorf("current from x: %+v", fromX)
		}

		refs, err := b.Refs(repo)
		must(t, err)
		wts := map[string]string{}
		for _, br := range refs.Branches {
			wts[br.Name] = br.Worktree
		}
		if want := map[string]string{"main": "", "feat/x": x, "feat/y": y}; !reflect.DeepEqual(wts, want) {
			t.Errorf("worktrees of branches %v", wts)
		}
		cleanup, err := b.BranchCleanup(repo, shared.BranchCleanupOptions{Base: "main"})
		must(t, err)
		if i := slices.IndexFunc(cleanup.Local, func(l shared.LocalCleanupBranch) bool { return l.Name == "feat/y" }); i < 0 || cleanup.Local[i].Worktree == nil || *cleanup.Local[i].Worktree != y {
			t.Errorf("cleanup %+v", cleanup.Local)
		}
		if info, err := b.RepoInfo(x); err != nil || info.MainWorktree == nil || *info.MainWorktree != repo {
			t.Errorf("x's main worktree: %+v, %v", info.MainWorktree, err)
		}
		if info, err := b.RepoInfo(repo); err != nil || info.MainWorktree != nil {
			t.Errorf("repo's main worktree: %+v, %v", info.MainWorktree, err)
		}

		expectCode(t, b.RemoveWorktree(repo, x, shared.ForceOptions{}), shared.CodeDirtyWorktree)
		for _, c := range []struct{ from, wt, want string }{{repo, repo, "main worktree"}, {x, x, "another tab"}} {
			if err := b.RemoveWorktree(c.from, c.wt, shared.ForceOptions{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("remove %s from %s: %v", c.wt, c.from, err)
			}
		}
		must(t, b.SetWorktreeLocked(repo, y, true))
		list, _ = b.Worktrees(repo)
		if i := slices.IndexFunc(list, func(w shared.Worktree) bool { return w.Name == "repo-y" }); i < 0 || !list[i].Locked {
			t.Error("repo-y is not locked")
		}
		if err := b.RemoveWorktree(repo, y, shared.ForceOptions{}); err == nil || !strings.Contains(err.Error(), "locked") {
			t.Errorf("remove locked: %v", err)
		}
		must(t, b.SetWorktreeLocked(repo, y, false))
		must(t, b.RemoveWorktree(repo, x, shared.ForceOptions{Force: true}))
		if exists(x, "") {
			t.Error("x is still there")
		}
		if !strings.Contains(git(t, repo, "branch", "--list", "feat/x"), "feat/x") {
			t.Error("the branch went with the worktree")
		}

		must(t, os.RemoveAll(y))
		list, _ = b.Worktrees(repo)
		if i := slices.IndexFunc(list, func(w shared.Worktree) bool { return w.Name == "repo-y" }); i < 0 || !list[i].Missing || list[i].Changes != nil {
			t.Errorf("missing y: %+v", list)
		}
		must(t, b.PruneWorktrees(repo))
		list, _ = b.Worktrees(repo)
		if len(list) != 1 || list[0].Name != filepath.Base(repo) {
			t.Errorf("after prune: %+v", list)
		}
	})

	t.Run("names the detached HEADs of other worktrees in the refs", func(t *testing.T) {
		repo := initRepo(t)
		commitFile(t, repo, "a.txt", "a\n", "first")
		if r, err := b.Refs(repo); err != nil || r.WorktreeHeads != nil {
			t.Errorf("none: %+v, %v", r.WorktreeHeads, err)
		}
		pre := filepath.Join(tempDir(t), "repo-pre")
		git(t, repo, "worktree", "add", "--detach", pre, "main")
		commitFile(t, pre, "b.txt", "b\n", "only in the worktree")
		sha := head(t, pre, "HEAD")

		// From the main folder: the worktree's HEAD, on a commit no branch holds (and git log --all shows).
		r, err := b.Refs(repo)
		if want := []shared.WorktreeHead{{Path: pre, Name: "repo-pre", SHA: sha}}; err != nil || !reflect.DeepEqual(r.WorktreeHeads, want) {
			t.Errorf("heads %+v, %v", r.WorktreeHeads, err)
		}
		if !strings.Contains(git(t, repo, "log", "--all", "--format=%H"), sha) {
			t.Error("git log --all does not show it")
		}
		// From the worktree itself, its HEAD is its own (head.detached), not another worktree's.
		own, err := b.Refs(pre)
		if err != nil || own.Head.SHA == nil || *own.Head.SHA != sha || !own.Head.Detached || own.WorktreeHeads != nil {
			t.Errorf("own %+v, %v", own, err)
		}

		// Its folder gone: still named (git keeps its HEAD until the worktree is pruned).
		must(t, os.RemoveAll(pre))
		r, _ = b.Refs(repo)
		if want := []shared.WorktreeHead{{Path: pre, Name: "repo-pre", SHA: sha, Missing: true}}; !reflect.DeepEqual(r.WorktreeHeads, want) {
			t.Errorf("missing heads %+v", r.WorktreeHeads)
		}
	})
}
