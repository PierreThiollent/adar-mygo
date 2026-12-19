package backend

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// write/__tests__/worktree.test.ts: staging, discarding, patches, commits and .gitignore.

func stagedNames(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, f := range strings.Split(git(t, dir, "diff", "--cached", "--name-only", "-z"), "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	sort.Strings(out)
	return out
}

func TestStaging(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	windows := runtime.GOOS == "windows"
	// '*' and '?' are not allowed in Windows file names: there a bracket glob shows the same (no globbing).
	star, q := "star*.txt", "q?[x].txt"
	if windows {
		star, q = "star[X].txt", "q[x].txt"
	}
	weird := []string{"with space.txt", "ünïcödé-ñ.txt", star, q, "-dash.txt"}

	t.Run("stages and unstages specific files, including weird names, without globbing", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "base.txt", "base\n", "base")
		for _, f := range weird {
			write(t, dir, f, f+"\n")
		}
		write(t, dir, "starX.txt", "must not match "+star+"\n")
		must(t, b.StageFiles(dir, []string{star}))
		if got := stagedNames(t, dir); !slices.Equal(got, []string{star}) {
			t.Errorf("staged %q", got)
		}
		must(t, b.StageFiles(dir, weird))
		if got := stagedNames(t, dir); !slices.Equal(got, sorted(weird)) {
			t.Errorf("staged %q", got)
		}
		must(t, b.UnstageFiles(dir, []string{star, "with space.txt"}))
		var rest []string
		for _, f := range weird {
			if f != star && f != "with space.txt" {
				rest = append(rest, f)
			}
		}
		if got := stagedNames(t, dir); !slices.Equal(got, sorted(rest)) || !exists(dir, star) {
			t.Errorf("staged %q", got)
		}
		must(t, b.StageAll(dir))
		if !slices.Contains(stagedNames(t, dir), "starX.txt") {
			t.Error("stageAll")
		}
		must(t, b.UnstageAll(dir))
		if got := stagedNames(t, dir); len(got) != 0 {
			t.Errorf("staged %q", got)
		}
	})

	t.Run("stages deletions and modifications", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, "b.txt", "b\n", "b")
		must(t, os.Remove(filepath.Join(dir, "a.txt")))
		write(t, dir, "b.txt", "changed\n")
		must(t, b.StageFiles(dir, []string{"a.txt", "b.txt"}))
		if s := status(t, dir); s != "D  a.txt\nM  b.txt" {
			t.Errorf("status %q", s)
		}
	})

	t.Run("works on an unborn branch", func(t *testing.T) {
		dir := initRepo(t)
		write(t, dir, "one.txt", "1\n")
		write(t, dir, "two words.txt", "2\n")
		must(t, b.StageFiles(dir, []string{"one.txt", "two words.txt"}))
		if got := stagedNames(t, dir); !slices.Equal(got, []string{"one.txt", "two words.txt"}) {
			t.Errorf("staged %q", got)
		}
		must(t, b.UnstageFiles(dir, []string{"two words.txt"}))
		if got := stagedNames(t, dir); !slices.Equal(got, []string{"one.txt"}) {
			t.Errorf("staged %q", got)
		}
		must(t, b.UnstageAll(dir))
		if got := stagedNames(t, dir); len(got) != 0 || !exists(dir, "one.txt") {
			t.Errorf("staged %q", got)
		}
	})

	t.Run("keeps an in-progress merge when unstaging everything", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "g.txt", "g\n", "g")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "h.txt", "h\n", "h")
		git(t, dir, "merge", "--no-commit", "--no-ff", "other")
		must(t, b.UnstageAll(dir))
		if !exists(dir, ".git/MERGE_HEAD") {
			t.Error("the merge is gone")
		}
	})

	t.Run("does not resolve conflicted files when unstaging everything", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "f.txt", "theirs\n", "theirs")
		commitFile(t, dir, "clean.txt", "clean\n", "clean")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "ours\n", "ours")
		b.Merge(dir, "other", shared.MergeOptions{})
		if !slices.Contains(stagedNames(t, dir), "clean.txt") {
			t.Error("clean.txt not staged")
		}
		must(t, b.UnstageAll(dir))
		if got := conflicted(t, dir); !slices.Equal(got, []string{"f.txt"}) {
			t.Errorf("conflicted %q", got)
		}
		if s := status(t, dir); s != "UU f.txt\n?? clean.txt" {
			t.Errorf("status %q", s)
		}
	})

	t.Run("stageAll never stages unresolved conflicts (their markers would be committed as resolved)", func(t *testing.T) {
		dir := initRepo(t)
		// ('*' is not allowed in Windows file names: there the untracked name is one the bracket glob matches.)
		weirdName, globMatch := "-dash [x]*.txt", "-dash [x]-glob.txt"
		if windows {
			weirdName, globMatch = "-dash [x].txt", "-dash x.txt"
		}
		commitFile(t, dir, "f.txt", "base\n", "base")
		commitFile(t, dir, weirdName, "base\n", "weird base")
		commitFile(t, dir, "g.txt", "g\n", "g")
		commitFile(t, dir, "gone.txt", "gone\n", "gone")
		commitFile(t, dir, ".gitignore", "*.log\n", "ignore")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "f.txt", "theirs\n", "theirs")
		commitFile(t, dir, weirdName, "theirs\n", "weird theirs")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "ours\n", "ours")
		commitFile(t, dir, weirdName, "ours\n", "weird ours")
		gitConflict(t, dir, "merge", "other")
		// Unrelated tweaks, including a name the weird conflicted path would match as a glob.
		write(t, dir, "g.txt", "g changed\n")
		write(t, dir, globMatch, "new\n")
		write(t, dir, "new dir/a.txt", "a\n")
		write(t, dir, "new dir/sub/b.txt", "b\n")
		write(t, dir, "new dir/skip.log", "ignored\n")
		must(t, os.Remove(filepath.Join(dir, "gone.txt")))

		must(t, b.StageAll(dir))
		if got := sorted(conflicted(t, dir)); !slices.Equal(got, sorted([]string{weirdName, "f.txt"})) {
			t.Errorf("conflicted %q", got)
		}
		if !strings.Contains(read(t, dir, "f.txt"), "<<<<<<<") {
			t.Error("markers gone")
		}
		want := sorted([]string{`A  "` + globMatch + `"`, `A  "new dir/a.txt"`, `A  "new dir/sub/b.txt"`, "D  gone.txt", "M  g.txt", `UU "` + weirdName + `"`, "UU f.txt"})
		if got := sorted(strings.Split(status(t, dir), "\n")); !slices.Equal(got, want) {
			t.Errorf("status %q", got)
		}
		if !exists(dir, ".git/MERGE_HEAD") {
			t.Error("the merge is gone")
		}
		// Without conflicts it stages everything, as before.
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveOurs}))
		must(t, b.ResolveConflict(dir, weirdName, shared.ConflictResolution{Kind: shared.ResolveTheirs}))
		write(t, dir, "late.txt", "late\n")
		must(t, b.StageAll(dir))
		if !strings.Contains(status(t, dir), "A  late.txt") {
			t.Error("late.txt not staged")
		}
	})

	t.Run("ignores empty path lists", func(t *testing.T) {
		dir := initRepo(t)
		write(t, dir, "x.txt", "x\n")
		must(t, b.StageFiles(dir, nil))
		if got := stagedNames(t, dir); len(got) != 0 {
			t.Errorf("staged %q", got)
		}
	})
}

func TestDiscard(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("reverts tracked files and deletes untracked ones (files and directories)", func(t *testing.T) {
		dir := initRepo(t)
		odd := "new file*.txt" // ('*' is not allowed in Windows file names)
		if runtime.GOOS == "windows" {
			odd = "new file[1].txt"
		}
		commitFile(t, dir, "tracked.txt", "original\n", "base")
		commitFile(t, dir, "keep.txt", "keep\n", "keep")
		write(t, dir, "tracked.txt", "modified\n")
		write(t, dir, "keep.txt", "keep modified\n")
		write(t, dir, odd, "new\n")
		write(t, dir, "newdir/a.txt", "a\n")
		write(t, dir, "newdir/sub/b.txt", "b\n")
		write(t, dir, ".gitignore", "ignored.log\n")
		write(t, dir, "newdir/ignored.log", "stay\n")
		must(t, b.DiscardFiles(dir, []string{"tracked.txt", odd, "newdir/"}))
		if read(t, dir, "tracked.txt") != "original\n" || read(t, dir, "keep.txt") != "keep modified\n" || exists(dir, odd) || exists(dir, "newdir/a.txt") || exists(dir, "newdir/sub") {
			t.Error("discard")
		}
		// Ignored files are kept (like git clean without -x), so the directory survives.
		if !exists(dir, "newdir/ignored.log") {
			t.Error("the ignored file went")
		}
	})

	t.Run("keeps staged changes when discarding unstaged ones", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "v1\n", "base")
		write(t, dir, "f.txt", "v2\n")
		git(t, dir, "add", "f.txt")
		write(t, dir, "f.txt", "v3\n")
		must(t, b.DiscardFiles(dir, []string{"f.txt"}))
		if read(t, dir, "f.txt") != "v2\n" || status(t, dir) != "M  f.txt" {
			t.Error("staged change lost")
		}
	})

	t.Run("rejects paths that escape the repository", func(t *testing.T) {
		parent := tempDir(t)
		dir := filepath.Join(parent, "repo")
		must(t, os.Mkdir(dir, 0o755))
		git(t, dir, "init", "-q", "-b", "main")
		write(t, parent, "outside.txt", "precious\n")
		expectCode(t, b.DiscardFiles(dir, []string{"../outside.txt"}), shared.CodeInvalidArgument)
		expectCode(t, b.DiscardFiles(dir, []string{filepath.Join(parent, "outside.txt")}), shared.CodeInvalidArgument)
		if read(t, parent, "outside.txt") != "precious\n" {
			t.Error("outside changed")
		}
	})

	t.Run("discardAll reverts everything unstaged and removes untracked files but keeps ignored ones", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, ".gitignore", "*.log\n", "ignore")
		commitFile(t, dir, "a.txt", "a\n", "a")
		write(t, dir, "a.txt", "changed\n")
		write(t, dir, "staged.txt", "staged\n")
		git(t, dir, "add", "staged.txt")
		write(t, dir, "untracked/x.txt", "x\n")
		write(t, dir, "debug.log", "log\n")
		must(t, b.DiscardAll(dir))
		if read(t, dir, "a.txt") != "a\n" || exists(dir, "untracked") || !exists(dir, "debug.log") || status(t, dir) != "A  staged.txt" {
			t.Errorf("status %q", status(t, dir))
		}
	})

	t.Run("discardAll works in a fresh repository", func(t *testing.T) {
		dir := initRepo(t)
		write(t, dir, "x.txt", "x\n")
		must(t, b.DiscardAll(dir))
		if exists(dir, "x.txt") {
			t.Error("x.txt still there")
		}
	})
}

func TestApplyPatch(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	const base = "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9\nline10\n"
	changed := strings.Replace(strings.Replace(base, "line1\n", "LINE1\n", 1), "line10\n", "LINE10\n", 1)

	t.Run("stages a single hunk and unstages it again with --reverse", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", base, "base")
		write(t, dir, "f.txt", changed)
		hunk := strings.Join([]string{"diff --git a/f.txt b/f.txt", "--- a/f.txt", "+++ b/f.txt", "@@ -1,3 +1,3 @@", "-line1", "+LINE1", " line2", " line3", ""}, "\n")
		must(t, b.ApplyPatch(dir, hunk, shared.PatchApplyOptions{Cached: true}))
		cached := git(t, dir, "diff", "--cached", "-U0")
		if !strings.Contains(cached, "+LINE1") || strings.Contains(cached, "LINE10") || !strings.Contains(git(t, dir, "diff", "-U0"), "+LINE10") {
			t.Error("hunk")
		}
		must(t, b.ApplyPatch(dir, hunk, shared.PatchApplyOptions{Cached: true, Reverse: true}))
		if d := git(t, dir, "diff", "--cached"); d != "" {
			t.Errorf("still staged %q", d)
		}
	})

	t.Run("discards a hunk from the working tree with --reverse (no trailing newline in patch)", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", base, "base")
		write(t, dir, "f.txt", changed)
		hunk := strings.Join([]string{"--- a/f.txt", "+++ b/f.txt", "@@ -8,3 +8,3 @@", " line8", " line9", "-line10", "+LINE10"}, "\n")
		must(t, b.ApplyPatch(dir, hunk, shared.PatchApplyOptions{Reverse: true}))
		if got := read(t, dir, "f.txt"); got != strings.Replace(base, "line1\n", "LINE1\n", 1) {
			t.Errorf("got %q", got)
		}
	})

	t.Run("rejects empty and non-applying patches", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", base, "base")
		expectCode(t, b.ApplyPatch(dir, "   ", shared.PatchApplyOptions{}), shared.CodeInvalidArgument)
		bad := strings.Join([]string{"--- a/f.txt", "+++ b/f.txt", "@@ -1,2 +1,2 @@", "-nope", "+NOPE", " line2", ""}, "\n")
		expectCode(t, b.ApplyPatch(dir, bad, shared.PatchApplyOptions{Cached: true}), shared.CodeGitFailed)
	})
}

func TestCommit(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("commits staged changes and returns the new sha", func(t *testing.T) {
		dir := initRepo(t)
		write(t, dir, "a.txt", "a\n")
		git(t, dir, "add", "a.txt")
		sha, err := b.Commit(dir, shared.CommitOptions{Message: "First commit\n\n#123 keeps hash lines\n"})
		if err != nil || sha != head(t, dir, "HEAD") || message(t, dir, "HEAD") != "First commit\n\n#123 keeps hash lines" {
			t.Errorf("got %q, %v", sha, err)
		}
	})

	t.Run("reports nothing to commit as INVALID_ARGUMENT", func(t *testing.T) {
		dir := initRepo(t)
		_, err := b.Commit(dir, shared.CommitOptions{Message: "empty"})
		expectCode(t, err, shared.CodeInvalidArgument)
		commitFile(t, dir, "a.txt", "a\n", "a")
		write(t, dir, "a.txt", "unstaged\n")
		_, err = b.Commit(dir, shared.CommitOptions{Message: "nothing staged"})
		if e := expectCode(t, err, shared.CodeInvalidArgument); e.Message != "Nothing staged to commit" {
			t.Errorf("message %q", e.Message)
		}
		_, err = b.Commit(dir, shared.CommitOptions{Message: "  "})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("amends (message only, and with staged changes), allow-empty, signoff", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "original")
		before := head(t, dir, "HEAD")
		_, err := b.Commit(dir, shared.CommitOptions{Message: "reworded", Amend: true})
		must(t, err)
		if subjects(t, dir, "HEAD")[0] != "reworded" || strings.TrimSpace(git(t, dir, "rev-list", "--count", "HEAD")) != "1" || head(t, dir, "HEAD") == before {
			t.Error("amend")
		}
		write(t, dir, "b.txt", "b\n")
		git(t, dir, "add", "b.txt")
		_, err = b.Commit(dir, shared.CommitOptions{Message: "reworded + b", Amend: true})
		must(t, err)
		if got := sorted(strings.Split(strings.TrimSpace(git(t, dir, "show", "--name-only", "--format=", "HEAD")), "\n")); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
			t.Errorf("files %q", got)
		}
		_, err = b.Commit(dir, shared.CommitOptions{Message: "empty one", AllowEmpty: true, Signoff: true})
		must(t, err)
		if !strings.Contains(git(t, dir, "log", "-1", "--format=%B"), "Signed-off-by: Test User <test@example.com>") {
			t.Error("signoff")
		}
	})

	t.Run("honours noVerify", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a sh hook")
		}
		dir := initRepo(t)
		hook(t, dir, "pre-commit", "echo \"hook says no\" >&2\nexit 1")
		write(t, dir, "a.txt", "a\n")
		git(t, dir, "add", "a.txt")
		_, err := b.Commit(dir, shared.CommitOptions{Message: "blocked"})
		if e := expectCode(t, err, shared.CodeGitFailed); !strings.Contains(e.Stderr, "hook says no") {
			t.Errorf("stderr %q", e.Stderr)
		}
		_, err = b.Commit(dir, shared.CommitOptions{Message: "skips hook", NoVerify: true})
		if err != nil || subjects(t, dir, "HEAD")[0] != "skips hook" {
			t.Errorf("noVerify: %v", err)
		}
	})
}

func TestAddToGitignore(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("creates, appends on a new line and skips duplicates", func(t *testing.T) {
		dir := initRepo(t)
		must(t, b.AddToGitignore(dir, "*.log"))
		if read(t, dir, ".gitignore") != "*.log\n" {
			t.Error("created")
		}
		write(t, dir, ".gitignore", "*.log\nbuild")
		must(t, b.AddToGitignore(dir, "dist/"))
		must(t, b.AddToGitignore(dir, "dist/"))
		if got := read(t, dir, ".gitignore"); got != "*.log\nbuild\ndist/\n" {
			t.Errorf("got %q", got)
		}
		expectCode(t, b.AddToGitignore(dir, "a\nb"), shared.CodeInvalidArgument)
	})

	t.Run("appends without re-encoding existing bytes that are not UTF-8", func(t *testing.T) {
		dir := initRepo(t)
		write(t, dir, ".gitignore", "# caf\xe9\r\n*.log")
		must(t, b.AddToGitignore(dir, "dist/"))
		if got := read(t, dir, ".gitignore"); got != "# caf\xe9\r\n*.log\r\ndist/\r\n" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("refuses to write through a symlinked .gitignore (into .git/config or outside the repo)", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links")
		}
		dir := initRepo(t)
		config := read(t, dir, ".git/config")
		must(t, os.Symlink(".git/config", filepath.Join(dir, ".gitignore")))
		if e := expectCode(t, b.AddToGitignore(dir, "*.log"), shared.CodeInvalidArgument); !strings.Contains(e.Message, "symbolic link") {
			t.Errorf("message %q", e.Message)
		}
		if read(t, dir, ".git/config") != config {
			t.Error("config changed")
		}
		// A dangling link must not create its target either.
		parent := tempDir(t)
		repo := filepath.Join(parent, "repo")
		must(t, os.Mkdir(repo, 0o755))
		git(t, repo, "init", "-q", "-b", "main")
		must(t, os.Symlink("../victim.txt", filepath.Join(repo, ".gitignore")))
		expectCode(t, b.AddToGitignore(repo, "/build/"), shared.CodeInvalidArgument)
		if exists(parent, "victim.txt") {
			t.Error("victim created")
		}
		// Nor a directory named .gitignore.
		other := initRepo(t)
		must(t, os.Mkdir(filepath.Join(other, ".gitignore"), 0o755))
		expectCode(t, b.AddToGitignore(other, "*.tmp"), shared.CodeInvalidArgument)
	})
}
