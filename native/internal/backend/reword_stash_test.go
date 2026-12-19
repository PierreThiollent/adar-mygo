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

// reword.test.ts and stash.test.ts.

// rewordRepo is base ← A ← B ← C, each adding its own file.
func rewordRepo(t *testing.T) (string, map[string]string) {
	t.Helper()
	dir := initRepo(t)
	shas := map[string]string{"base": commitFile(t, dir, "base.txt", "base\n", "base")}
	for _, n := range []string{"A", "B", "C"} {
		shas[n] = commitFile(t, dir, n+".txt", n+"\n", n+" subject")
	}
	return dir, shas
}

func message(t *testing.T, dir, rev string) string {
	return strings.TrimRight(git(t, dir, "log", "-1", "--format=%B", rev), "\n")
}

func treeOf(t *testing.T, dir, rev string) string {
	return strings.TrimSpace(git(t, dir, "rev-parse", rev+"^{tree}"))
}

// allTrees is every commit's tree, sorted (recreated commits get new committer dates, which reorders git log).
func allTrees(t *testing.T, dir string) []string {
	out := strings.Split(strings.TrimSpace(git(t, dir, "log", "--format=%T")), "\n")
	sort.Strings(out)
	return out
}

func hook(t *testing.T, dir, name, body string) {
	t.Helper()
	file := filepath.Join(dir, ".git", "hooks", name)
	must(t, os.MkdirAll(filepath.Dir(file), 0o755))
	must(t, os.WriteFile(file, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
}

func TestRewordCommit(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	reword := func(t *testing.T, dir, sha, msg string) shared.RewordResult {
		t.Helper()
		res, err := b.RewordCommit(dir, sha, msg)
		must(t, err)
		if !res.OK {
			t.Fatalf("not ok: %+v", res)
		}
		return res
	}
	info := func(t *testing.T, dir, sha string) shared.RewordInfo {
		t.Helper()
		i, err := b.RewordInfo(dir, sha)
		must(t, err)
		return i
	}

	t.Run("edits the HEAD message without committing staged changes", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		write(t, dir, "staged.txt", "staged\n")
		git(t, dir, "add", "staged.txt")
		write(t, dir, "A.txt", "unstaged edit\n")
		res := reword(t, dir, shas["C"], "C reworded\n\nWith a body")
		if deref(res.PreviousHead) != shas["C"] || deref(res.NewSHA) != head(t, dir, "HEAD") {
			t.Errorf("result %+v", res)
		}
		if message(t, dir, "HEAD") != "C reworded\n\nWith a body" || treeOf(t, dir, "HEAD") != treeOf(t, dir, shas["C"]) || head(t, dir, "HEAD^") != shas["B"] {
			t.Error("commit")
		}
		if !strings.Contains(status(t, dir), "A  staged.txt") || read(t, dir, "A.txt") != "unstaged edit\n" || strings.TrimSpace(git(t, dir, "symbolic-ref", "HEAD")) != "refs/heads/main" {
			t.Error("working tree")
		}
		if gs := strings.TrimSpace(git(t, dir, "reflog", "-1", "--format=%gs", "main")); gs != "adar: edit message of "+shas["C"][:7] {
			t.Errorf("reflog %q", gs)
		}
	})

	t.Run("edits an older commit, keeping later commits, trees, authors and uncommitted work", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		write(t, dir, "C.txt", "dirty\n")
		write(t, dir, "new.txt", "untracked\n")
		write(t, dir, "B.txt", "staged edit\n")
		git(t, dir, "add", "B.txt")
		git(t, dir, "add", "-N", "new.txt") // intent-to-add: git stash cannot even handle this
		authors := func() string { return strings.TrimSpace(git(t, dir, "log", "--format=%an|%ae|%ad", "--date=raw")) }
		before := authors()
		fi, _ := os.Stat(filepath.Join(dir, "A.txt"))

		res := reword(t, dir, shas["A"], "A reworded")
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"C subject", "B subject", "A reworded", "base"}) {
			t.Errorf("subjects %q", got)
		}
		if deref(res.NewSHA) != head(t, dir, "HEAD~2") || message(t, dir, deref(res.NewSHA)) != "A reworded" {
			t.Error("new sha")
		}
		if treeOf(t, dir, "HEAD") != treeOf(t, dir, shas["C"]) || treeOf(t, dir, "HEAD~1") != treeOf(t, dir, shas["B"]) || head(t, dir, "HEAD~3") != shas["base"] {
			t.Error("trees")
		}
		if authors() != before {
			t.Error("authors changed")
		}
		st := strings.Split(status(t, dir), "\n")
		sort.Strings(st)
		want := []string{"M  B.txt", " A new.txt", " M C.txt"}
		sort.Strings(want)
		if !slices.Equal(st, want) || read(t, dir, "new.txt") != "untracked\n" {
			t.Errorf("status %q", st)
		}
		if after, _ := os.Stat(filepath.Join(dir, "A.txt")); !after.ModTime().Equal(fi.ModTime()) {
			t.Error("A.txt was checked out")
		}
	})

	t.Run("never touches ignored files, stashes or checkout hooks", func(t *testing.T) {
		dir := initRepo(t)
		// A secret committed by mistake, then untracked and ignored; the real one lives on locally.
		commitFile(t, dir, ".env", "API_KEY=placeholder\n", "add env")
		middle := commitFile(t, dir, "b.txt", "b\n", "add b")
		git(t, dir, "rm", "-q", "--cached", ".env")
		commitFile(t, dir, ".gitignore", ".env\n", "stop tracking env")
		write(t, dir, ".env", "API_KEY=REAL-SECRET\n")
		write(t, dir, "scratch.txt", "mine\n")
		git(t, dir, "stash", "push", "-q", "--include-untracked", "-m", "user wip")
		write(t, dir, ".env", "API_KEY=REAL-SECRET\n")
		hook(t, dir, "post-checkout", `echo ran > "$GIT_DIR/../checkout-hook-ran"`)

		reword(t, dir, middle, "add b (reworded)")
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"stop tracking env", "add b (reworded)", "add env"}) {
			t.Errorf("subjects %q", got)
		}
		if read(t, dir, ".env") != "API_KEY=REAL-SECRET\n" || strings.TrimSpace(git(t, dir, "stash", "list", "--format=%gs")) != "On main: user wip" || exists(dir, "checkout-hook-ran") || status(t, dir) != "" {
			t.Error("touched something")
		}
	})

	t.Run("edits the root commit and keeps merges intact when rewriting across them", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		git(t, dir, "checkout", "-q", "-b", "side", shas["A"])
		side := commitFile(t, dir, "side.txt", "side\n", "side work")
		git(t, dir, "checkout", "-q", "main")
		git(t, dir, "merge", "-q", "--no-ff", "-m", "Merge side", "side")
		after := commitFile(t, dir, "after.txt", "after\n", "after merge")
		trees := allTrees(t, dir)

		// Before the merge: the merge is recreated with the rewritten first parent and the untouched side branch.
		reword(t, dir, shas["B"], "B reworded")
		if !slices.Equal(allTrees(t, dir), trees) {
			t.Error("trees changed")
		}
		merge := strings.Fields(git(t, dir, "rev-list", "--parents", "-n", "1", "HEAD~1"))
		if len(merge) != 3 || merge[2] != side || message(t, dir, "HEAD~1^1~1") != "B reworded" || message(t, dir, "HEAD") != "after merge" || head(t, dir, "HEAD") == after {
			t.Errorf("merge %q", merge)
		}
		// The merge itself, and the root commit (every commit is recreated).
		reword(t, dir, head(t, dir, "HEAD~1"), "Merge side (edited)")
		if n := len(strings.Fields(git(t, dir, "rev-list", "--parents", "-n", "1", "HEAD~1"))); n != 3 {
			t.Error("the merge lost a parent")
		}
		reword(t, dir, shas["base"], "root reworded")
		if got := subjects(t, dir, "--first-parent"); !slices.Equal(got, []string{"after merge", "Merge side (edited)", "C subject", "B reworded", "A subject", "root reworded"}) {
			t.Errorf("subjects %q", got)
		}
		if !slices.Equal(allTrees(t, dir), trees) || len(strings.Split(strings.TrimSpace(git(t, dir, "rev-list", "--max-parents=0", "HEAD")), "\n")) != 1 {
			t.Error("trees or roots")
		}
	})

	t.Run("works on a detached HEAD", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		git(t, dir, "checkout", "-q", "--detach")
		reword(t, dir, shas["B"], "B detached")
		if _, err := gitMayFail(dir, []string{"symbolic-ref", "-q", "HEAD"}, gitOpts{}); err == nil {
			t.Error("no longer detached")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"C subject", "B detached", "A subject", "base"}) || head(t, dir, "main") != shas["C"] {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("is a no-op when the message is unchanged (whitespace cleanup included)", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		res := reword(t, dir, shas["B"], "B subject   \n\n\n")
		if deref(res.NewSHA) != shas["B"] || head(t, dir, "HEAD") != shas["C"] {
			t.Errorf("result %+v", res)
		}
	})

	t.Run("refuses commits outside the branch, operations in progress, shallow edges and empty messages", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		_, err := b.RewordCommit(dir, shas["B"], "   ")
		expectCode(t, err, shared.CodeInvalidArgument)

		git(t, dir, "checkout", "-q", "-b", "side", shas["A"])
		side := commitFile(t, dir, "side.txt", "side\n", "side work")
		git(t, dir, "checkout", "-q", "main")
		if info(t, dir, side).Editable {
			t.Error("a commit of another branch is editable")
		}
		_, err = b.RewordCommit(dir, side, "nope")
		expectCode(t, err, shared.CodeInvalidArgument)

		// A merge in progress (conflicts) blocks editing.
		git(t, dir, "checkout", "-q", "-b", "conflict", shas["C"])
		commitFile(t, dir, "C.txt", "theirs\n", "conflicting")
		git(t, dir, "checkout", "-q", "main")
		ours := commitFile(t, dir, "C.txt", "ours\n", "ours change")
		gitConflict(t, dir, "merge", "conflict")
		if r := deref(info(t, dir, ours).Reason); !strings.Contains(r, "merge in progress") {
			t.Errorf("reason %q", r)
		}
		_, err = b.RewordCommit(dir, ours, "nope")
		expectCode(t, err, shared.CodeInvalidArgument)
		git(t, dir, "merge", "--abort")

		// Shallow clones: the boundary commit has parents git never downloaded.
		origin := tempDir(t)
		git(t, origin, "clone", "-q", "--bare", dir, "origin.git")
		parent := tempDir(t)
		git(t, parent, "clone", "-q", "--depth", "2", "file://"+filepath.Join(origin, "origin.git"), "work")
		shallow := filepath.Join(parent, "work")
		git(t, shallow, "config", "user.name", "Test User")
		git(t, shallow, "config", "user.email", "test@example.com")
		boundary := head(t, shallow, "HEAD~1")
		if r := deref(info(t, shallow, boundary).Reason); !strings.Contains(r, "shallow clone") {
			t.Errorf("reason %q", r)
		}
		_, err = b.RewordCommit(shallow, boundary, "nope")
		expectCode(t, err, shared.CodeInvalidArgument)
		if n := strings.TrimSpace(git(t, shallow, "rev-list", "--count", "HEAD")); n != "2" {
			t.Errorf("%s commits", n)
		}
		if !info(t, shallow, "HEAD").Editable { // its parent is there
			t.Error("HEAD of a shallow clone is not editable")
		}
		reword(t, shallow, head(t, shallow, "HEAD"), "top reworded")
		if head(t, shallow, "HEAD^") != boundary {
			t.Error("parent changed")
		}
	})

	t.Run("runs the commit-msg hook, which can reject or amend the message", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		hook(t, dir, "commit-msg", `grep -q "^feat" "$1" || { echo "subject must start with feat" >&2; exit 1; }
echo "Change-Id: I42" >> "$1"`)
		_, err := b.RewordCommit(dir, shas["A"], "A reworded")
		if e := expectCode(t, err, shared.CodeInvalidArgument); !strings.Contains(e.Message, "commit-msg hook rejected the message:\nsubject must start with feat") || head(t, dir, "HEAD") != shas["C"] {
			t.Errorf("message %q", e.Message)
		}
		res := reword(t, dir, shas["A"], "feat: A reworded")
		if message(t, dir, deref(res.NewSHA)) != "feat: A reworded\nChange-Id: I42" || message(t, dir, "HEAD") != "C subject" {
			t.Error("hook")
		}
	})

	t.Run("signs the recreated commits when commit.gpgSign is set, and changes nothing if signing fails", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a sh script as gpg")
		}
		dir, shas := rewordRepo(t)
		fake := filepath.Join(tempDir(t), "fake-gpg")
		must(t, os.WriteFile(fake, []byte("#!/bin/sh\ncat >/dev/null\nprintf \"\\n[GNUPG:] SIG_CREATED D 1 8 00 0 FAKE\\n\" >&2\nprintf -- \"-----BEGIN PGP SIGNATURE-----\\nfake\\n-----END PGP SIGNATURE-----\\n\"\n"), 0o755))
		git(t, dir, "config", "commit.gpgSign", "true")
		git(t, dir, "config", "gpg.program", fake)
		reword(t, dir, shas["B"], "B signed")
		for _, rev := range []string{"HEAD", "HEAD~1"} {
			if !strings.Contains(git(t, dir, "cat-file", "commit", rev), "gpgsig -----BEGIN PGP SIGNATURE-----") {
				t.Errorf("%s is not signed", rev)
			}
		}
		if strings.Contains(git(t, dir, "cat-file", "commit", "HEAD~2"), "gpgsig") {
			t.Error("A was signed")
		}
		before := head(t, dir, "HEAD")
		git(t, dir, "config", "gpg.program", "false")
		_, err := b.RewordCommit(dir, shas["A"], "A unsigned?")
		expectCode(t, err, shared.CodeGitFailed)
		if head(t, dir, "HEAD") != before {
			t.Error("HEAD moved")
		}
		// git would tidy this author when signing: refuse rather than change it.
		git(t, dir, "config", "gpg.program", fake)
		odd := "tree " + treeOf(t, dir, "HEAD") + "\nparent " + head(t, dir, "HEAD") + "\nauthor \"Doe, John\" <q@x> 1700000000 -0000\ncommitter I <i@x> 1700000000 +0000\n\nodd\n"
		oddSHA := strings.TrimSpace(runGit(t, dir, []string{"hash-object", "-t", "commit", "-w", "--stdin", "--literally"}, gitOpts{input: odd}))
		git(t, dir, "update-ref", "refs/heads/main", oddSHA)
		_, err = b.RewordCommit(dir, shas["A"], "A again")
		if e := expectCode(t, err, shared.CodeInvalidArgument); !strings.Contains(e.Message, "unusual author") || head(t, dir, "HEAD") != oddSHA {
			t.Errorf("message %q", e.Message)
		}
	})

	t.Run("keeps non-UTF-8 messages readable (commits are rewritten as UTF-8)", func(t *testing.T) {
		dir := initRepo(t)
		git(t, dir, "config", "i18n.commitEncoding", "ISO-8859-1")
		latin1 := func(text string) string {
			file := filepath.Join(dir, ".git", "MSG")
			must(t, os.WriteFile(file, []byte(text), 0o644))
			return file
		}
		write(t, dir, "a.txt", "a\n")
		git(t, dir, "add", "a.txt")
		git(t, dir, "commit", "-q", "-F", latin1("Caf\xe9 first\n"))
		first := head(t, dir, "HEAD")
		write(t, dir, "b.txt", "b\n")
		git(t, dir, "add", "b.txt")
		git(t, dir, "commit", "-q", "-F", latin1("Cr\xe8me second\n"))

		if m := info(t, dir, first).Message; m != "Café first" {
			t.Errorf("message %q", m)
		}
		reword(t, dir, first, "Café first — edited ñ")
		if got := git(t, dir, "log", "--encoding=UTF-8", "--format=%s"); got != "Crème second\nCafé first — edited ñ\n" {
			t.Errorf("log %q", got)
		}
		if strings.Contains(git(t, dir, "cat-file", "commit", "HEAD~1"), "encoding") || !strings.Contains(git(t, dir, "cat-file", "commit", "HEAD"), "encoding ISO-8859-1") {
			t.Error("encodings")
		}
	})

	t.Run("copies later commits byte for byte, odd author lines and extra headers included", func(t *testing.T) {
		dir, shas := rewordRepo(t)
		// Commits as importers or other tools write them: git itself would tidy these author lines.
		craft := func(author, subject string) {
			body := "tree " + treeOf(t, dir, "HEAD") + "\nparent " + head(t, dir, "HEAD") + "\nauthor " + author + "\ncommitter Importer <imp@x> 1700000000 +0000\nchange-id zzkqxyl\n\n" + subject + "\n"
			sha := strings.TrimSpace(runGit(t, dir, []string{"hash-object", "-t", "commit", "-w", "--stdin", "--literally"}, gitOpts{input: body}))
			git(t, dir, "update-ref", "refs/heads/main", sha)
		}
		craft("\"Doe, John\" <q@x> 1700000000 -0000", "quoted author")
		craft("<svn@x> 1700000100 +0099", "no author name")
		authorLines := func(rev string) []string {
			var out []string
			for _, l := range strings.Split(git(t, dir, "cat-file", "commit", rev), "\n") {
				if regexp.MustCompile(`^(author|change-id) `).MatchString(l) {
					out = append(out, l)
				}
			}
			return out
		}
		before := [][]string{authorLines("HEAD"), authorLines("HEAD~1")}
		reword(t, dir, shas["B"], "B reworded")
		if after := [][]string{authorLines("HEAD"), authorLines("HEAD~1")}; !slices.EqualFunc(after, before, slices.Equal[[]string]) {
			t.Errorf("author lines %q, were %q", after, before)
		}
		if !strings.Contains(git(t, dir, "cat-file", "commit", "HEAD"), "committer Test User <test@example.com>") {
			t.Error("committer")
		}
		if got := subjects(t, dir, "HEAD"); !slices.Equal(got, []string{"no author name", "quoted author", "C subject", "B reworded", "A subject", "base"}) {
			t.Errorf("subjects %q", got)
		}
	})

	t.Run("reports where the commit already is: upstream, other branches and tags", func(t *testing.T) {
		_, repo, _ := cloneSetup(t)
		pushed := head(t, repo, "HEAD")
		git(t, repo, "branch", "feature")
		git(t, repo, "tag", "v1.0")
		local := commitFile(t, repo, "local.txt", "x\n", "local only")
		if i := info(t, repo, pushed); !i.Editable || i.IsHead || i.Rewritten != 2 || deref(i.Branch) != "main" || deref(i.Upstream) != "origin/main" ||
			!slices.Equal(i.LocalBranches, []string{"feature"}) || len(i.RemoteBranches) != 0 || !slices.Equal(i.Tags, []string{"v1.0"}) {
			t.Errorf("pushed %+v", i)
		}
		if i := info(t, repo, local); !i.Editable || !i.IsHead || i.Rewritten != 1 || i.Upstream != nil || len(i.LocalBranches) != 0 || len(i.Tags) != 0 || i.Message != "local only" {
			t.Errorf("local %+v", i)
		}
	})
}

func stashList(t *testing.T, dir string) []string {
	var out []string
	for _, l := range strings.Split(git(t, dir, "stash", "list", "--format=%gs"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestStash(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	apply := func(t *testing.T, dir string, i int, opts shared.StashApplyOptions) shared.OperationResult {
		t.Helper()
		res, err := b.StashApply(dir, i, opts)
		must(t, err)
		return res
	}

	t.Run("saves with a message and untracked files, then pops restoring the index", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		write(t, dir, "a.txt", "staged\n")
		git(t, dir, "add", "a.txt")
		write(t, dir, "new file.txt", "untracked\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{Message: "my work", IncludeUntracked: true}))
		if status(t, dir) != "" || !strings.HasSuffix(stashList(t, dir)[0], "my work") {
			t.Error("not stashed")
		}
		res := apply(t, dir, 0, shared.StashApplyOptions{Pop: true, RestoreIndex: true})
		opIs(t, "pop", res, nil, true, nil, shared.RepoOperationStateNone)
		if s := status(t, dir); s != "M  a.txt\n?? \"new file.txt\"" || len(stashList(t, dir)) != 0 {
			t.Errorf("status %q", s)
		}
	})

	t.Run("reports nothing to stash as INVALID_ARGUMENT", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		if e := expectCode(t, b.StashSave(dir, shared.StashSaveOptions{}), shared.CodeInvalidArgument); !strings.Contains(e.Message, "No local changes") {
			t.Errorf("message %q", e.Message)
		}
		write(t, dir, "untracked.txt", "x\n")
		expectCode(t, b.StashSave(dir, shared.StashSaveOptions{IncludeUntracked: false}), shared.CodeInvalidArgument)
	})

	t.Run("stashes only the given paths and supports keepIndex", func(t *testing.T) {
		// A glob as a literal file name ('*' is not allowed in Windows file names: a bracket glob there).
		glob := "b*.txt"
		if runtime.GOOS == "windows" {
			glob = "b[X].txt"
		}
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, glob, "b\n", "b")
		commitFile(t, dir, "bX.txt", "x\n", "x")
		write(t, dir, "a.txt", "a2\n")
		write(t, dir, glob, "b2\n")
		write(t, dir, "bX.txt", "x2\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{Paths: []string{glob}}))
		if s := status(t, dir); s != " M a.txt\n M bX.txt" || read(t, dir, glob) != "b\n" {
			t.Errorf("status %q", s)
		}
		git(t, dir, "add", "a.txt")
		must(t, b.StashSave(dir, shared.StashSaveOptions{KeepIndex: true}))
		if s := status(t, dir); s != "M  a.txt" {
			t.Errorf("status %q", s)
		}
	})

	t.Run("applies keeping the stash, drops, and validates indexes", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		write(t, dir, "a.txt", "one\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{Message: "one"}))
		write(t, dir, "a.txt", "two\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{Message: "two"}))
		if res := apply(t, dir, 1, shared.StashApplyOptions{}); !res.OK || read(t, dir, "a.txt") != "one\n" || len(stashList(t, dir)) != 2 {
			t.Errorf("apply %+v", res)
		}
		git(t, dir, "checkout", "--", "a.txt")
		must(t, b.StashDrop(dir, 0))
		if l := stashList(t, dir); len(l) != 1 || !strings.HasSuffix(l[0], "one") {
			t.Errorf("list %q", l)
		}
		expectCode(t, b.StashDrop(dir, 5), shared.CodeNotFound)
		_, err := b.StashApply(dir, -1, shared.StashApplyOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("returns conflicts when popping onto a changed file and keeps the stash", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		write(t, dir, "f.txt", "stashed\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{}))
		commitFile(t, dir, "f.txt", "committed\n", "change")
		res := apply(t, dir, 0, shared.StashApplyOptions{Pop: true, RestoreIndex: true})
		opIs(t, "pop", res, nil, false, []string{"f.txt"}, shared.RepoOperationStateNone)
		if len(stashList(t, dir)) != 1 {
			t.Error("the stash was dropped")
		}
		v, err := b.ConflictVersions(dir, "f.txt")
		if err != nil || deref(v.Ours) != "committed\n" || deref(v.Theirs) != "stashed\n" || v.Kind != shared.ConflictBothModified {
			t.Errorf("versions %+v, %v", v, err)
		}
	})

	t.Run("refuses to apply over local changes that would be overwritten", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "f.txt", "base\n", "base")
		write(t, dir, "f.txt", "stashed\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{}))
		write(t, dir, "f.txt", "dirty\n")
		_, err := b.StashApply(dir, 0, shared.StashApplyOptions{})
		expectCode(t, err, shared.CodeDirtyWorktree)
		if read(t, dir, "f.txt") != "dirty\n" {
			t.Error("overwritten")
		}
	})

	t.Run("keeps staged changes (incl. a rename) when applying with restoreIndex, and applies the stash", func(t *testing.T) {
		// Original data-loss scenario: git stash apply --index with a dirty index reset the index to HEAD, then
		// failed with "would be overwritten by merge ... Index was not unstashed".
		dir := initRepo(t)
		write(t, dir, "README.md", "hello\n")
		write(t, dir, "a.txt", "a\n")
		commitFile(t, dir, "old.txt", "old\n", "base")
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-q", "-m", "files")
		write(t, dir, "a.txt", "a\nstashed\n")
		write(t, dir, "staged-in-stash.txt", "idx\n")
		git(t, dir, "add", "staged-in-stash.txt")
		must(t, b.StashSave(dir, shared.StashSaveOptions{Message: "other work"}))
		if status(t, dir) != "" {
			t.Fatal("not stashed")
		}
		write(t, dir, "README.md", "hello\nstaged\n")
		git(t, dir, "add", "README.md")
		git(t, dir, "mv", "old.txt", "new.txt")
		staged := strings.TrimSpace(git(t, dir, "write-tree"))

		res := apply(t, dir, 0, shared.StashApplyOptions{Pop: true, RestoreIndex: true})
		opIs(t, "pop", res, nil, true, nil, shared.RepoOperationStateNone)
		if !strings.Contains(res.Message, "staging was kept") {
			t.Errorf("message %q", res.Message)
		}
		// The user's staging survived...
		if got := strings.Split(strings.TrimSpace(git(t, dir, "diff", "--cached", "--name-status", "-M", "HEAD")), "\n"); !slices.Equal(got, []string{"M\tREADME.md", "R100\told.txt\tnew.txt", "A\tstaged-in-stash.txt"}) {
			t.Errorf("staged %q", got)
		}
		// ...and the stash was applied (its tracked change unstaged) and dropped.
		if read(t, dir, "README.md") != "hello\nstaged\n" || read(t, dir, "a.txt") != "a\nstashed\n" || strings.TrimSpace(git(t, dir, "diff", "--name-only")) != "a.txt" || len(stashList(t, dir)) != 0 {
			t.Error("stash not applied")
		}
		if staged == strings.TrimSpace(git(t, dir, "rev-parse", "HEAD^{tree}")) {
			t.Error("staging empty")
		}
	})

	t.Run("falls back to applying without the index when the staged part no longer applies", func(t *testing.T) {
		dir := initRepo(t)
		var lines []string
		for i := 1; i <= 10; i++ {
			lines = append(lines, "line "+itoa(int64(i)))
		}
		commitFile(t, dir, "f.txt", strings.Join(lines, "\n")+"\n", "base")
		stashed := slices.Clone(lines)
		stashed[1] = "line 2 stashed"
		write(t, dir, "f.txt", strings.Join(stashed, "\n")+"\n")
		git(t, dir, "add", "f.txt")
		must(t, b.StashSave(dir, shared.StashSaveOptions{}))
		// A nearby committed change breaks the context of the stash's index patch, not the 3-way merge.
		committed := slices.Clone(lines)
		committed[4] = "line 5 committed"
		commitFile(t, dir, "f.txt", strings.Join(committed, "\n")+"\n", "change")

		res := apply(t, dir, 0, shared.StashApplyOptions{RestoreIndex: true})
		opIs(t, "apply", res, nil, true, nil, "")
		if !strings.Contains(res.Message, "applied as unstaged changes") || !strings.Contains(read(t, dir, "f.txt"), "line 2 stashed\nline 3\nline 4\nline 5 committed\n") || status(t, dir) != " M f.txt" {
			t.Errorf("result %+v", res)
		}
	})

	t.Run("restores the index saved before a failed --index attempt, then applies without --index", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		commitFile(t, dir, "b.txt", "b\n", "b")
		write(t, dir, "a.txt", "stashed\n")
		must(t, b.StashSave(dir, shared.StashSaveOptions{}))
		write(t, dir, "b.txt", "b2\n")
		// Simulate git resetting/altering the index and then failing the --index apply.
		b.gitOverride = func(repo string, args []string) (string, string, int, bool) {
			if len(args) > 0 && args[0] == "stash" && slices.Contains(args, "--index") {
				git(t, repo, "add", "b.txt")
				return "", "error: Your local changes to the following files would be overwritten by merge:\n  b.txt\nIndex was not unstashed.\n", 1, true
			}
			return "", "", 0, false
		}
		defer func() { b.gitOverride = nil }()
		res := apply(t, dir, 0, shared.StashApplyOptions{RestoreIndex: true})
		opIs(t, "apply", res, nil, true, nil, "")
		if s := status(t, dir); s != " M a.txt\n M b.txt" || read(t, dir, "a.txt") != "stashed\n" {
			t.Errorf("status %q", s)
		}
	})
}
