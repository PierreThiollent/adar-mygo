package backend

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// conflicts.test.ts and interactive.test.ts.

// commitAllDated stages everything and commits with the next fake date.
func commitAllDated(t *testing.T, dir, message string) {
	t.Helper()
	git(t, dir, "add", "-A")
	d := nextDate()
	runGit(t, dir, []string{"commit", "-q", "-m", message}, gitOpts{env: map[string]string{"GIT_AUTHOR_DATE": d, "GIT_COMMITTER_DATE": d}})
}

// gitConflict runs a git command expected to stop on conflicts.
func gitConflict(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := gitMayFail(dir, args, gitOpts{}); err == nil {
		t.Fatalf("git %s did not stop", strings.Join(args, " "))
	}
}

func conflicted(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, r := range strings.Split(git(t, dir, "ls-files", "-u", "-z"), "\x00") {
		if _, p, ok := strings.Cut(r, "\t"); ok && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

var conflictChunk = regexp.MustCompile(`<<<<<<<[\s\S]*>>>>>>> other\n`)

func TestNonUTF8TextConflicts(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	version := func(v string) string { return "// Fran\xe7ois M\xfcller\nvalue=" + v + "\nfooter \xa9\n" }
	latin1Conflict := func(t *testing.T) string {
		dir := initRepo(t)
		write(t, dir, "f.txt", version("1"))
		commitAllDated(t, dir, "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		write(t, dir, "f.txt", version("2"))
		commitAllDated(t, dir, "theirs")
		git(t, dir, "checkout", "-q", "main")
		write(t, dir, "f.txt", version("3"))
		commitAllDated(t, dir, "ours")
		gitConflict(t, dir, "merge", "other")
		return dir
	}

	t.Run("reports them like binary files (whole-side resolutions only) and flags nonUtf8", func(t *testing.T) {
		dir := latin1Conflict(t)
		v, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		if v.Kind != shared.ConflictBothModified || !v.Binary || !v.NonUTF8 || v.Symlink || deref(v.Base)+deref(v.Ours)+deref(v.Theirs)+deref(v.Merged) != "" {
			t.Errorf("got %+v", v)
		}
		// "ours" keeps every byte (git checkout --ours).
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveOurs}))
		if read(t, dir, "f.txt") != version("3") || len(conflicted(t, dir)) != 0 {
			t.Error("ours did not keep the bytes")
		}
	})

	t.Run("refuses a content resolution built from the lossy UTF-8 decode, leaving the bytes alone", func(t *testing.T) {
		dir := latin1Conflict(t)
		before := read(t, dir, "f.txt")
		// What the merge editor used to send: the conflict chunk resolved in text decoded as UTF-8.
		content := regexp.MustCompile(`<<<<<<<[\s\S]*?>>>>>>> other\n`).ReplaceAllString(strings.ToValidUTF8(before, "\xef\xbf\xbd"), "value=3\n")
		if !strings.Contains(content, "Fran\xef\xbf\xbdois") {
			t.Fatalf("content %q", content)
		}
		expectCode(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: content}), shared.CodeInvalidArgument)
		if read(t, dir, "f.txt") != before || !slices.Equal(conflicted(t, dir), []string{"f.txt"}) {
			t.Error("the bytes changed")
		}
	})

	t.Run("still accepts content with a genuine U+FFFD in UTF-8 files", func(t *testing.T) {
		dir := initRepo(t)
		const fffd = "\xef\xbf\xbd"
		commitFile(t, dir, "u.txt", "x "+fffd+"\nbase\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "u.txt", "x "+fffd+"\ntheirs\n", "theirs")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "u.txt", "x "+fffd+"\nours\n", "ours")
		gitConflict(t, dir, "merge", "other")
		v, err := b.ConflictVersions(dir, "u.txt")
		must(t, err)
		if v.Binary || deref(v.Ours) != "x "+fffd+"\nours\n" || v.NonUTF8 {
			t.Errorf("got %+v", v)
		}
		must(t, b.ResolveConflict(dir, "u.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "x " + fffd + "\nboth\n", Expected: v.Merged}))
		if read(t, dir, "u.txt") != "x "+fffd+"\nboth\n" || len(conflicted(t, dir)) != 0 {
			t.Error("not resolved")
		}
	})
}

func TestFilesChangedOnDiskWhileTheEditorWasOpen(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	conflictRepo := func(t *testing.T) string {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "import a\n\nbase\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "f.txt", "import a\n\ntheirs\n", "theirs")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "import a\n\nours\n", "ours")
		gitConflict(t, dir, "merge", "other")
		return dir
	}

	t.Run("refuses (CONFLICT) to overwrite external edits made after the versions were loaded", func(t *testing.T) {
		dir := conflictRepo(t)
		v, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		// The user fixes the imports in their editor, outside the conflict chunk.
		write(t, dir, "f.txt", strings.Replace(read(t, dir, "f.txt"), "import a", "import a, b", 1))
		e := expectCode(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: conflictChunk.ReplaceAllString(deref(v.Merged), "ours\n"), Expected: v.Merged}), shared.CodeConflict)
		if !strings.Contains(e.Message, "changed on disk") || !strings.Contains(read(t, dir, "f.txt"), "import a, b") || !slices.Equal(conflicted(t, dir), []string{"f.txt"}) {
			t.Errorf("got %+v", e)
		}
		// An absent file was expected but one exists.
		expectCode(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "x\n", ExpectedAbsent: true}), shared.CodeConflict)

		// After reloading, the save goes through.
		fresh, err := b.ConflictVersions(dir, "f.txt")
		must(t, err)
		content := conflictChunk.ReplaceAllString(deref(fresh.Merged), "ours\n")
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: content, Expected: fresh.Merged}))
		if read(t, dir, "f.txt") != "import a, b\n\nours\n" || len(conflicted(t, dir)) != 0 {
			t.Errorf("after reloading: %q", read(t, dir, "f.txt"))
		}
	})

	t.Run("keeps accepting resolutions without expected (whole-content writes)", func(t *testing.T) {
		dir := conflictRepo(t)
		must(t, b.ResolveConflict(dir, "f.txt", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "resolved\n"}))
		if read(t, dir, "f.txt") != "resolved\n" {
			t.Error("not written")
		}
		// The TS test also refuses expected: 42: Go's types rule it out.
	})
}

func TestSymbolicLinkConflicts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links")
	}
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	// base: link → a.txt; feature: link → b.txt; main (upstream): link → ../secret, a file outside the repository.
	// Rebasing feature onto main leaves the upstream link in the worktree.
	symlinkConflict := func(t *testing.T) string {
		parent := tempDir(t)
		must(t, os.WriteFile(filepath.Join(parent, "secret"), []byte("TOP SECRET KEY\n"), 0o644))
		dir := filepath.Join(parent, "repo")
		must(t, os.Mkdir(dir, 0o755))
		git(t, dir, "init", "-q", "-b", "main")
		link := filepath.Join(dir, "link")
		write(t, dir, "a.txt", "a\n")
		write(t, dir, "b.txt", "b\n")
		must(t, os.Symlink("a.txt", link))
		commitAllDated(t, dir, "base")
		git(t, dir, "checkout", "-q", "-b", "feature")
		must(t, os.Remove(link))
		must(t, os.Symlink("b.txt", link))
		commitAllDated(t, dir, "feature link")
		git(t, dir, "checkout", "-q", "main")
		must(t, os.Remove(link))
		must(t, os.Symlink("../secret", link))
		commitAllDated(t, dir, "upstream link")
		git(t, dir, "checkout", "-q", "feature")
		gitConflict(t, dir, "rebase", "main")
		return dir
	}

	t.Run("never reads through the worktree link and offers whole-side resolutions only", func(t *testing.T) {
		dir := symlinkConflict(t)
		if target, _ := os.Readlink(filepath.Join(dir, "link")); target != "../secret" {
			t.Fatalf("link %s", target)
		}
		v, err := b.ConflictVersions(dir, "link")
		must(t, err)
		if !v.Binary || !v.Symlink || deref(v.Base)+deref(v.Ours)+deref(v.Theirs)+deref(v.Merged) != "" || strings.Contains(deref(v.Merged)+deref(v.Ours)+deref(v.Theirs), "SECRET") {
			t.Errorf("got %+v", v)
		}
	})

	t.Run("refuses a content resolution (it would replace the link with a regular file) and resolves by side", func(t *testing.T) {
		dir := symlinkConflict(t)
		link := filepath.Join(dir, "link")
		expectCode(t, b.ResolveConflict(dir, "link", shared.ConflictResolution{Kind: shared.ResolveContent, Content: "TOP SECRET KEY\n"}), shared.CodeInvalidArgument)
		if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Error("the link was replaced")
		}
		if regexp.MustCompile(`(?m)^100644`).MatchString(git(t, dir, "ls-files", "-s", "--", "link")) || !slices.Equal(conflicted(t, dir), []string{"link"}) {
			t.Error("the index changed")
		}
		// "theirs" (the commit being rebased) restores its link as a link.
		must(t, b.ResolveConflict(dir, "link", shared.ConflictResolution{Kind: shared.ResolveTheirs}))
		if target, _ := os.Readlink(link); target != "b.txt" || !regexp.MustCompile(`(?m)^120000 `).MatchString(git(t, dir, "ls-files", "-s", "--", "link")) {
			t.Errorf("link %s", target)
		}
	})
}

// linearRepo is base ← A ← B ← C ← D on main, each commit adding its own file.
func linearRepo(t *testing.T) (dir, base string) {
	t.Helper()
	dir = initRepo(t)
	base = commitFile(t, dir, "base.txt", "base\n", "base")
	for _, name := range []string{"A", "B", "C", "D"} {
		write(t, dir, name+".txt", name+"\n")
		git(t, dir, "add", name+".txt")
		runGit(t, dir, []string{"commit", "-q", "-F", "-"}, gitOpts{input: name + " subject\n\n" + name + " body\n"})
	}
	return dir, base
}

func lsFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, f := range strings.Split(git(t, dir, "ls-files"), "\n") {
		if f != "" {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func stateOf(t *testing.T, b *Backend, dir string) shared.RepoOperationState {
	t.Helper()
	info, err := b.RepoInfo(dir)
	must(t, err)
	return info.State
}

func TestRebaseCommits(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("lists base..HEAD oldest first, and everything for ROOT", func(t *testing.T) {
		dir, base := linearRepo(t)
		commits, err := b.RebaseCommits(dir, base)
		must(t, err)
		if got := subjectsOf(commits); !slices.Equal(got, []string{"A subject", "B subject", "C subject", "D subject"}) {
			t.Errorf("subjects %q", got)
		}
		if c := commits[0]; c.Body != "A body" || !slices.Equal(c.Parents, []string{base}) || c.AuthorName != "Test User" {
			t.Errorf("A %+v", c)
		}
		all, err := b.RebaseCommits(dir, "ROOT")
		if err != nil || len(all) != 5 || all[0].Subject != "base" {
			t.Errorf("ROOT %q, %v", subjectsOf(all), err)
		}
		_, err = b.RebaseCommits(dir, "nope")
		expectCode(t, err, shared.CodeNotFound)
	})
}

func TestInteractiveRebase(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	todoFrom := func(t *testing.T, dir, base string, edit func(items []shared.RebaseTodoItem) []shared.RebaseTodoItem) []shared.RebaseTodoItem {
		t.Helper()
		commits, err := b.RebaseCommits(dir, base)
		must(t, err)
		var items []shared.RebaseTodoItem
		for _, c := range commits {
			items = append(items, shared.RebaseTodoItem{Action: shared.RebasePick, SHA: c.SHA, Subject: c.Subject})
		}
		return edit(items)
	}
	with := func(i shared.RebaseTodoItem, action shared.RebaseAction, message string) shared.RebaseTodoItem {
		i.Action, i.Message = action, message
		return i
	}
	run := func(t *testing.T, dir, base string, todo []shared.RebaseTodoItem, opts shared.InteractiveRebaseOptions) shared.OperationResult {
		t.Helper()
		res, err := b.InteractiveRebase(dir, base, todo, opts)
		must(t, err)
		return res
	}
	lastBody := func(t *testing.T, dir, rev string) string {
		return strings.TrimSpace(git(t, dir, "log", "-1", "--format=%B", rev))
	}
	showNames := func(t *testing.T, dir, rev string) []string {
		out := strings.Split(strings.TrimSpace(git(t, dir, "show", "--name-only", "--format=", rev)), "\n")
		sort.Strings(out)
		return out
	}

	t.Run("reorders and drops commits", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[3], i[1], with(i[2], shared.RebaseDrop, ""), i[0]}
		})
		res := run(t, dir, base, todo, shared.InteractiveRebaseOptions{})
		if !res.OK || len(res.Conflicts) != 0 || res.State != shared.RepoOperationStateNone {
			t.Errorf("result %+v", res)
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"A subject", "B subject", "D subject", "base"}) {
			t.Errorf("subjects %q", got)
		}
		if got := lsFiles(t, dir); !slices.Equal(got, []string{"A.txt", "B.txt", "D.txt", "base.txt"}) {
			t.Errorf("files %q", got)
		}
		// Message/todo files of finished rebases are removed.
		if tmp := b.TmpDir(); tmp != "" {
			entries, _ := os.ReadDir(tmp)
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "rebase-"+RepoKey(dir)+"-") {
					t.Errorf("left over: %s", e.Name())
				}
			}
		}
	})

	t.Run("rewords a commit keeping its author and content", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], with(i[1], shared.RebaseReword, "New B\n\nWith 'quotes' and #hash\n"), i[2], i[3]}
		})
		if !run(t, dir, base, todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if got := lastBody(t, dir, "HEAD~2"); got != "New B\n\nWith 'quotes' and #hash" {
			t.Errorf("message %q", got)
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "C subject", "New B", "A subject", "base"}) || len(lsFiles(t, dir)) != 5 {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("squashes with a combined message when none is provided", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], with(i[1], shared.RebaseSquash, ""), i[2], i[3]}
		})
		if !run(t, dir, base, todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "C subject", "A subject", "base"}) {
			t.Errorf("subjects %q", got)
		}
		if got := lastBody(t, dir, "HEAD~2"); got != "A subject\n\nA body\n\nB subject\n\nB body" {
			t.Errorf("message %q", got)
		}
		if got := showNames(t, dir, "HEAD~2"); !slices.Equal(got, []string{"A.txt", "B.txt"}) {
			t.Errorf("files %q", got)
		}
	})

	t.Run("squashes with a provided message", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], with(i[1], shared.RebaseSquash, "A+B+C"), with(i[2], shared.RebaseSquash, ""), i[3]}
		})
		if !run(t, dir, base, todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "A+B+C", "base"}) {
			t.Errorf("subjects %q", got)
		}
		if got := showNames(t, dir, "HEAD~1"); !slices.Equal(got, []string{"A.txt", "B.txt", "C.txt"}) {
			t.Errorf("files %q", got)
		}
	})

	t.Run("fixes up into the previous commit keeping its message", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], i[1], with(i[2], shared.RebaseFixup, ""), with(i[3], shared.RebaseFixup, "")}
		})
		if !run(t, dir, base, todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"B subject", "A subject", "base"}) || lastBody(t, dir, "HEAD") != "B subject\n\nB body" || len(lsFiles(t, dir)) != 5 {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("stops at an edit and continues (with an amend message)", func(t *testing.T) {
		dir, base := linearRepo(t)
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], with(i[1], shared.RebaseEdit, ""), with(i[2], shared.RebaseReword, "C reworded"), i[3]}
		})
		res := run(t, dir, base, todo, shared.InteractiveRebaseOptions{})
		if res.OK || len(res.Conflicts) != 0 || res.State != shared.RepoOperationStateRebaseInteractive || !regexp.MustCompile(`paused at [0-9a-f]+ B subject`).MatchString(res.Message) {
			t.Fatalf("result %+v", res)
		}
		write(t, dir, "B.txt", "B edited\n")
		git(t, dir, "add", "B.txt")
		done, err := b.ContinueOperation(dir, shared.ContinueOptions{Message: "B amended"})
		if err != nil || !done.OK || done.State != shared.RepoOperationStateNone {
			t.Fatalf("continue %+v, %v", done, err)
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "C reworded", "B amended", "A subject", "base"}) || read(t, dir, "B.txt") != "B edited\n" || status(t, dir) != "" {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("rebases from the root commit", func(t *testing.T) {
		dir, _ := linearRepo(t)
		todo := todoFrom(t, dir, "ROOT", func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return append([]shared.RebaseTodoItem{with(i[0], shared.RebaseReword, "New root"), with(i[1], shared.RebaseSquash, "Root + A")}, i[2:]...)
		})
		if !run(t, dir, "ROOT", todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "C subject", "B subject", "Root + A"}) {
			t.Errorf("subjects %q", got)
		}
		if strings.TrimSpace(git(t, dir, "rev-list", "--max-parents=0", "HEAD")) != head(t, dir, "HEAD~3") {
			t.Error("root")
		}
	})

	t.Run("reports conflicts while rebasing and can be aborted", func(t *testing.T) {
		dir := initRepo(t)
		base := commitFile(t, dir, "f.txt", "1\n", "base")
		commitFile(t, dir, "f.txt", "2\n", "two")
		commitFile(t, dir, "f.txt", "3\n", "three")
		before := head(t, dir, "HEAD")
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem { return []shared.RebaseTodoItem{i[1], i[0]} })
		res := run(t, dir, base, todo, shared.InteractiveRebaseOptions{})
		if res.OK || !slices.Equal(res.Conflicts, []string{"f.txt"}) || res.State != shared.RepoOperationStateRebaseInteractive {
			t.Errorf("result %+v", res)
		}
		must(t, b.AbortOperation(dir))
		if head(t, dir, "HEAD") != before {
			t.Error("not aborted")
		}
	})

	t.Run("rejects invalid todo lists without touching the repository", func(t *testing.T) {
		dir, base := linearRepo(t)
		before := head(t, dir, "HEAD")
		pick := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem { return i })
		for _, c := range []struct {
			base string
			todo []shared.RebaseTodoItem
		}{
			{base, append([]shared.RebaseTodoItem{with(pick[0], shared.RebaseSquash, "")}, pick[1:]...)},
			{base, []shared.RebaseTodoItem{pick[0], pick[0], pick[1], pick[2]}},
			{base, pick[1:]},
			{base, append(slices.Clone(pick), shared.RebaseTodoItem{Action: shared.RebasePick, SHA: base, Subject: "base"})},
			{base, nil},
			{"--root", pick},
		} {
			_, err := b.InteractiveRebase(dir, c.base, c.todo, shared.InteractiveRebaseOptions{})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		if head(t, dir, "HEAD") != before || status(t, dir) != "" {
			t.Error("the repository changed")
		}
	})

	t.Run("refuses to silently flatten merge commits (and the changes made in them) unless asked", func(t *testing.T) {
		// A ← B ← Merge(side S, plus a fix made while merging) ← C
		dir := initRepo(t)
		a := commitFile(t, dir, "a.txt", "a\n", "A")
		git(t, dir, "checkout", "-q", "-b", "side")
		commitFile(t, dir, "s.txt", "s\n", "S")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "b.txt", "b\n", "B")
		git(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
		write(t, dir, "merge-fixup.txt", "only in the merge\n")
		git(t, dir, "add", "merge-fixup.txt")
		d := nextDate()
		runGit(t, dir, []string{"commit", "-q", "-m", "Merge side"}, gitOpts{env: map[string]string{"GIT_AUTHOR_DATE": d, "GIT_COMMITTER_DATE": d}})
		commitFile(t, dir, "c.txt", "c\n", "C")
		before := head(t, dir, "HEAD")

		for base, want := range map[string]int{a: 1, "ROOT": 1, "HEAD~1": 0} {
			if n, err := b.RebaseMergeCount(dir, base); err != nil || n != want {
				t.Errorf("merges since %s: %d, %v", base, n, err)
			}
		}
		_, err := b.RebaseMergeCount(dir, "nope")
		expectCode(t, err, shared.CodeNotFound)

		// The todo lists B, S, C only; starting it unchanged would linearise the history and lose merge-fixup.txt.
		todo := todoFrom(t, dir, a, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem { return i })
		var names []string
		for _, i := range todo {
			names = append(names, i.Subject)
		}
		sort.Strings(names)
		if !slices.Equal(names, []string{"B", "C", "S"}) {
			t.Errorf("todo %q", names)
		}
		_, err = b.InteractiveRebase(dir, a, todo, shared.InteractiveRebaseOptions{})
		if e := expectCode(t, err, shared.CodeInvalidArgument); !strings.Contains(e.Message, "merge commit") {
			t.Errorf("message %q", e.Message)
		}
		if head(t, dir, "HEAD") != before || stateOf(t, b, dir) != shared.RepoOperationStateNone || !exists(dir, "merge-fixup.txt") {
			t.Error("the repository changed")
		}
		// Explicit opt-in (after the UI confirmed): flattened, as git does with --no-rebase-merges.
		if !run(t, dir, a, todo, shared.InteractiveRebaseOptions{FlattenMerges: true}).OK {
			t.Error("not ok")
		}
		if n := strings.TrimSpace(git(t, dir, "rev-list", "--merges", "--count", "HEAD")); n != "0" {
			t.Errorf("%s merges left", n)
		}
		// Linear ranges need no opt-in.
		ldir, lbase := linearRepo(t)
		if n, err := b.RebaseMergeCount(ldir, lbase); err != nil || n != 0 {
			t.Errorf("linear: %d, %v", n, err)
		}
	})

	t.Run("autostashes local changes", func(t *testing.T) {
		dir, base := linearRepo(t)
		write(t, dir, "A.txt", "local change\n")
		todo := todoFrom(t, dir, base, func(i []shared.RebaseTodoItem) []shared.RebaseTodoItem {
			return []shared.RebaseTodoItem{i[0], i[1], i[3], i[2]}
		})
		if !run(t, dir, base, todo, shared.InteractiveRebaseOptions{}).OK {
			t.Fatal("not ok")
		}
		if read(t, dir, "A.txt") != "local change\n" || !slices.Equal(subjects(t, dir, "HEAD")[:2], []string{"C subject", "D subject"}) {
			t.Error("autostash")
		}
	})
}

func TestRebaseState(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	marker := func(dir string) string { return filepath.Join(dir, ".git", InteractiveRebaseMarker) }
	// divergedRepo: main: base ← ours; other: base ← theirs (both change f.txt).
	divergedRepo := func(t *testing.T) string {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		git(t, dir, "checkout", "-q", "-b", "other")
		commitFile(t, dir, "f.txt", "theirs\n", "theirs")
		git(t, dir, "checkout", "-q", "main")
		commitFile(t, dir, "f.txt", "ours\n", "ours")
		git(t, dir, "checkout", "-q", "other")
		return dir
	}
	fileExists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	t.Run("reports a plain (merge-backend) rebase as rebase, also when started from a terminal", func(t *testing.T) {
		dir := divergedRepo(t)
		res, err := b.Rebase(dir, "main")
		if err != nil || res.OK || !slices.Equal(res.Conflicts, []string{"f.txt"}) || res.State != shared.RepoOperationStateRebase {
			t.Errorf("result %+v, %v", res, err)
		}
		// git itself marks it "interactive".
		if !fileExists(filepath.Join(dir, ".git", "rebase-merge", "interactive")) || fileExists(marker(dir)) {
			t.Error("markers")
		}
		b.AbortOperation(dir)
		if s := stateOf(t, b, dir); s != shared.RepoOperationStateNone {
			t.Errorf("after abort: %s", s)
		}
		// A plain rebase started from a terminal.
		gitConflict(t, dir, "rebase", "main")
		if s := stateOf(t, b, dir); s != shared.RepoOperationStateRebase {
			t.Errorf("from a terminal: %s", s)
		}
		git(t, dir, "rebase", "--abort")
	})

	t.Run("reports an interactive rebase as rebase-interactive and removes its marker when it ends", func(t *testing.T) {
		dir, base := linearRepo(t)
		commits, err := b.RebaseCommits(dir, base)
		must(t, err)
		var todo []shared.RebaseTodoItem
		for i, c := range commits {
			action := shared.RebasePick
			if i == 1 {
				action = shared.RebaseEdit
			}
			todo = append(todo, shared.RebaseTodoItem{Action: action, SHA: c.SHA, Subject: c.Subject})
		}
		if res, _ := b.InteractiveRebase(dir, base, todo, shared.InteractiveRebaseOptions{}); res.State != shared.RepoOperationStateRebaseInteractive {
			t.Fatalf("state %s", res.State)
		}
		if !fileExists(marker(dir)) || stateOf(t, b, dir) != shared.RepoOperationStateRebaseInteractive {
			t.Error("marker or state")
		}
		if res, _ := b.ContinueOperation(dir, shared.ContinueOptions{}); res.State != shared.RepoOperationStateNone {
			t.Errorf("continue: %s", res.State)
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"D subject", "C subject", "B subject", "A subject", "base"}) || fileExists(marker(dir)) {
			t.Errorf("subjects %q", got)
		}
		// Aborted from Adar.
		if res, _ := b.InteractiveRebase(dir, base, todo, shared.InteractiveRebaseOptions{}); res.State != shared.RepoOperationStateRebaseInteractive {
			t.Fatalf("state %s", res.State)
		}
		must(t, b.AbortOperation(dir))
		if fileExists(marker(dir)) || stateOf(t, b, dir) != shared.RepoOperationStateNone {
			t.Error("after abort")
		}
	})

	t.Run("drops a stale marker once the rebase ended outside Adar, so the next plain rebase is not interactive", func(t *testing.T) {
		dir, base := linearRepo(t)
		commits, _ := b.RebaseCommits(dir, base)
		var todo []shared.RebaseTodoItem
		for i, c := range commits {
			action := shared.RebasePick
			if i == 0 {
				action = shared.RebaseEdit
			}
			todo = append(todo, shared.RebaseTodoItem{Action: action, SHA: c.SHA, Subject: c.Subject})
		}
		if res, _ := b.InteractiveRebase(dir, base, todo, shared.InteractiveRebaseOptions{}); res.State != shared.RepoOperationStateRebaseInteractive {
			t.Fatalf("state %s", res.State)
		}
		git(t, dir, "rebase", "--abort")
		if !fileExists(marker(dir)) {
			t.Error("marker gone too early")
		}
		if s := stateOf(t, b, dir); s != shared.RepoOperationStateNone || fileExists(marker(dir)) {
			t.Errorf("state %s, marker %v", s, fileExists(marker(dir)))
		}
		// A marker left behind (e.g. aborted from a terminal and never observed) does not leak into a plain rebase.
		other := divergedRepo(t)
		must(t, os.WriteFile(marker(other), []byte("stale\n"), 0o644))
		if res, _ := b.Rebase(other, "main"); res.OK || res.State != shared.RepoOperationStateRebase {
			t.Errorf("plain rebase %+v", res)
		}
		b.AbortOperation(other)
	})
}
