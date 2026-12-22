package backend

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// Integration tests for log / refs / commit details / file history / blame on temp repos (history.test.ts).

func TestBuildLogArgs(t *testing.T) {
	t.Run("puts --exclude before --all and always ends revisions with --", func(t *testing.T) {
		args, _, err := BuildLogArgs(shared.LogOptions{}, false, 10, 5)
		must(t, err)
		for _, a := range []string{"--date-order", "--max-count=11", "--skip=5"} {
			if !slices.Contains(args, a) {
				t.Errorf("no %s in %q", a, args)
			}
		}
		all := slices.Index(args, "--all")
		if ex := slices.Index(args, "--exclude=refs/stash"); ex < 0 || all < 0 || ex > all {
			t.Errorf("--exclude after --all: %q", args)
		}
		if len(args) == 0 || args[len(args)-1] != "--" {
			t.Errorf("does not end with --: %q", args)
		}
		if DefaultLogRevisions[len(DefaultLogRevisions)-1] != "--all" {
			t.Error("DefaultLogRevisions does not end with --all")
		}
	})

	t.Run("maps search modes", func(t *testing.T) {
		search := func(mode shared.CommitSearchMode, text string) ([]string, bool) {
			args, literal, err := BuildLogArgs(shared.LogOptions{Search: &shared.CommitSearch{Mode: mode, Text: text}}, false, 1, 0)
			must(t, err)
			return args, literal
		}
		args, _ := search(shared.CommitSearchMessage, "Fix")
		for _, a := range []string{"--grep=Fix", "-i", "-F"} {
			if !slices.Contains(args, a) {
				t.Errorf("message: no %s in %q", a, args)
			}
		}
		if args, _ := search(shared.CommitSearchAuthor, "ann"); !slices.Contains(args, "--author=ann") {
			t.Errorf("author: %q", args)
		}
		if args, _ := search(shared.CommitSearchContent, "foo("); !slices.Contains(args, "-Gfoo(") {
			t.Errorf("content: %q", args)
		}
		args, literal := search(shared.CommitSearchPath, "src/*.ts")
		if len(args) < 2 || !reflect.DeepEqual(args[len(args)-2:], []string{"--", "src/*.ts"}) || literal {
			t.Errorf("path: %q, literal %v", args, literal)
		}
	})

	t.Run("rejects option-like revisions", func(t *testing.T) {
		_, _, err := BuildLogArgs(shared.LogOptions{Revisions: []string{"--output=/tmp/x"}}, false, 1, 0)
		if err == nil || !strings.Contains(err.Error(), "Invalid revision") {
			t.Errorf("got %v", err)
		}
	})
}

func subjectsOf(commits []shared.Commit) []string {
	var out []string
	for _, c := range commits {
		out = append(out, c.Subject)
	}
	return out
}

func TestLog(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	repo := initTestRepo(t)
	var shas []string
	for i := 1; i <= 9; i++ {
		write(t, repo, "counter.txt", itoa(int64(i))+"\n")
		if i == 7 {
			write(t, repo, "docs/guide.md", "needle in a haystack\n")
		}
		msg := "commit " + itoa(int64(i))
		if i == 3 {
			msg = "Fix: Important BUG\n\nLonger body\nwith two lines"
		}
		if i == 5 {
			shas = append(shas, commitAll(t, repo, msg, "Ann Other <ann@other.io>"))
		} else {
			shas = append(shas, commitAll(t, repo, msg))
		}
	}
	git(t, repo, "checkout", "-q", "-b", "feature")
	write(t, repo, "feature.txt", "f1\n")
	shas = append(shas, commitAll(t, repo, "feature 1"))
	write(t, repo, "feature.txt", "f2\n")
	shas = append(shas, commitAll(t, repo, "feature 2"))
	git(t, repo, "checkout", "-q", "main")
	write(t, repo, "counter.txt", "stashed\n")
	git(t, repo, "stash", "push", "-q", "-m", "wip stash")

	log := func(t *testing.T, opts shared.LogOptions) shared.CommitPage {
		t.Helper()
		page, err := b.Log(repo, opts)
		must(t, err)
		return page
	}

	t.Run("paginates with hasMore over all refs (stash excluded)", func(t *testing.T) {
		first := log(t, shared.LogOptions{MaxCount: 5})
		if len(first.Commits) != 5 || !first.HasMore || first.Commits[0].Subject != "feature 2" {
			t.Errorf("first page: %v, more %v", subjectsOf(first.Commits), first.HasMore)
		}
		for _, s := range subjectsOf(first.Commits) {
			if strings.Contains(s, "wip stash") {
				t.Error("the stash is in the log")
			}
		}
		last := log(t, shared.LogOptions{MaxCount: 5, Skip: 10})
		if len(last.Commits) != 1 || last.HasMore || len(last.Commits[0].Parents) != 0 {
			t.Errorf("last page: %+v", last)
		}
		exact := log(t, shared.LogOptions{MaxCount: 11})
		if len(exact.Commits) != 11 || exact.HasMore {
			t.Errorf("exact page: %d, more %v", len(exact.Commits), exact.HasMore)
		}
	})

	t.Run("parses multiline messages", func(t *testing.T) {
		page := log(t, shared.LogOptions{MaxCount: 100})
		i := slices.IndexFunc(page.Commits, func(c shared.Commit) bool { return c.Subject == "Fix: Important BUG" })
		if i < 0 {
			t.Fatal("no Fix commit")
		}
		fix := page.Commits[i]
		if fix.Body != "Longer body\nwith two lines" || fix.AuthorName != "Test User" || fix.AuthorEmail != "test@example.com" || fix.AuthorDate <= 1_700_000_000 || len(fix.ShortSHA) < 7 {
			t.Errorf("got %+v", fix)
		}
	})

	t.Run("restricts to given revisions", func(t *testing.T) {
		mainOnly := log(t, shared.LogOptions{Revisions: []string{"main"}, MaxCount: 100})
		if len(mainOnly.Commits) != 9 || slices.ContainsFunc(mainOnly.Commits, func(c shared.Commit) bool { return strings.HasPrefix(c.Subject, "feature") }) {
			t.Errorf("main: %v", subjectsOf(mainOnly.Commits))
		}
		if got := subjectsOf(log(t, shared.LogOptions{Revisions: []string{"main..feature"}}).Commits); !reflect.DeepEqual(got, []string{"feature 2", "feature 1"}) {
			t.Errorf("range: %q", got)
		}
		_, err := b.Log(repo, shared.LogOptions{Revisions: []string{"-n1"}})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("searches by message, author, sha, content and path", func(t *testing.T) {
		search := func(mode shared.CommitSearchMode, text string) shared.CommitPage {
			return log(t, shared.LogOptions{Search: &shared.CommitSearch{Mode: mode, Text: text}})
		}
		if got := subjectsOf(search(shared.CommitSearchMessage, "important bug").Commits); !reflect.DeepEqual(got, []string{"Fix: Important BUG"}) {
			t.Errorf("message: %q", got)
		}
		if got := subjectsOf(search(shared.CommitSearchAuthor, "ANN OTHER").Commits); !reflect.DeepEqual(got, []string{"commit 5"}) {
			t.Errorf("author: %q", got)
		}
		bySHA := search(shared.CommitSearchSHA, shas[6][:9])
		if len(bySHA.Commits) != 1 || bySHA.Commits[0].SHA != shas[6] || bySHA.HasMore {
			t.Errorf("sha: %+v", bySHA)
		}
		if got := search(shared.CommitSearchSHA, "deadbeefdeadbeef").Commits; len(got) != 0 {
			t.Errorf("unknown sha: %v", subjectsOf(got))
		}
		if got := subjectsOf(search(shared.CommitSearchContent, "needle").Commits); !reflect.DeepEqual(got, []string{"commit 7"}) {
			t.Errorf("content: %q", got)
		}
		if got := subjectsOf(search(shared.CommitSearchPath, "docs").Commits); !reflect.DeepEqual(got, []string{"commit 7"}) {
			t.Errorf("path search: %q", got)
		}
		if got := subjectsOf(log(t, shared.LogOptions{Path: "feature.txt"}).Commits); !reflect.DeepEqual(got, []string{"feature 2", "feature 1"}) {
			t.Errorf("path: %q", got)
		}
	})

	t.Run("returns an empty page for an empty repository", func(t *testing.T) {
		empty := initTestRepo(t)
		for _, opts := range []shared.LogOptions{{}, {Revisions: []string{"HEAD"}}} {
			page, err := b.Log(empty, opts)
			if err != nil || len(page.Commits) != 0 || page.HasMore {
				t.Errorf("%+v: %+v, %v", opts, page, err)
			}
		}
	})

	t.Run("rejects non-repositories with NOT_A_REPO", func(t *testing.T) {
		_, err := b.Log(tempDir(t), shared.LogOptions{})
		expectCode(t, err, shared.CodeNotARepo)
		_, err = b.Log(filepath.Join(tempDir(t), "not", "here"), shared.LogOptions{})
		expectCode(t, err, shared.CodeNotFound)
		_, err = b.Refs(tempDir(t))
		expectCode(t, err, shared.CodeNotARepo)
		_, err = b.Status(tempDir(t))
		expectCode(t, err, shared.CodeNotARepo)
	})
}

func refByName(refs []shared.Ref, name string) shared.Ref {
	for _, r := range refs {
		if r.Name == name {
			return r
		}
	}
	return shared.Ref{}
}

func namesOf(refs []shared.Ref) []string {
	var out []string
	for _, r := range refs {
		out = append(out, r.Name)
	}
	return out
}

func isInt(p *int, n int) bool { return p != nil && *p == n }

func TestRefs(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	base := tempDir(t)
	remote := filepath.Join(base, "remote.git")
	git(t, base, "init", "-q", "--bare", "-b", "main", remote)
	repo := filepath.Join(base, "work")
	must(t, os.Mkdir(repo, 0o755))
	git(t, repo, "init", "-q", "--template=", "-b", "main")
	configureRepo(t, repo)
	write(t, repo, "a.txt", "a\n")
	c1 := commitAll(t, repo, "first")
	git(t, repo, "remote", "add", "origin", remote)
	git(t, repo, "push", "-q", "-u", "origin", "main")
	git(t, repo, "checkout", "-q", "-b", "feature/gone")
	commitAll(t, repo, "gone work")
	git(t, repo, "push", "-q", "-u", "origin", "feature/gone")
	git(t, repo, "checkout", "-q", "main")
	git(t, repo, "push", "-q", "origin", "--delete", "feature/gone")
	git(t, repo, "fetch", "-q", "--prune", "origin")
	git(t, repo, "remote", "set-head", "origin", "main")
	git(t, repo, "tag", "v-light")
	git(t, repo, "tag", "-a", "v1.0", "-m", "Release one\n\nWith notes", c1)

	// Another clone pushes a commit so that main is behind; then a local commit makes it ahead too.
	other := filepath.Join(base, "other")
	git(t, base, "clone", "-q", remote, other)
	configureRepo(t, other)
	write(t, other, "b.txt", "b\n")
	commitAll(t, other, "from other")
	git(t, other, "push", "-q", "origin", "main")
	git(t, repo, "fetch", "-q", "origin")
	write(t, repo, "c.txt", "c\n")
	commitAll(t, repo, "local ahead")

	git(t, repo, "branch", "zz-local")
	write(t, repo, "a.txt", "changed\n")
	write(t, repo, "untracked.txt", "u\n")
	git(t, repo, "stash", "push", "-q", "-u", "-m", "my stash")
	git(t, repo, "checkout", "-q", "zz-local")
	write(t, repo, "a.txt", "second\n")
	git(t, repo, "stash", "push", "-q")
	git(t, repo, "checkout", "-q", "main")

	refs := func(t *testing.T, dir string) shared.RefsResult {
		t.Helper()
		r, err := b.Refs(dir)
		must(t, err)
		return r
	}

	t.Run("lists branches with tracking info, HEAD first", func(t *testing.T) {
		r := refs(t, repo)
		if r.Head.Branch == nil || *r.Head.Branch != "main" || r.Head.Detached {
			t.Errorf("head %+v", r.Head)
		}
		if got := namesOf(r.Branches); !reflect.DeepEqual(got, []string{"main", "feature/gone", "zz-local"}) {
			t.Fatalf("branches %q", got)
		}
		main := r.Branches[0]
		if !main.IsHead || main.Upstream != "origin/main" || !isInt(main.Ahead, 1) || !isInt(main.Behind, 1) || main.Type != shared.RefTypeBranch || main.FullName != "refs/heads/main" || r.Head.SHA == nil || main.SHA != *r.Head.SHA {
			t.Errorf("main %+v", main)
		}
		if g := r.Branches[1]; g.Upstream != "origin/feature/gone" || !g.UpstreamGone || g.IsHead {
			t.Errorf("gone %+v", g)
		}
		if r.Branches[2].Upstream != "" {
			t.Errorf("zz-local has upstream %q", r.Branches[2].Upstream)
		}
	})

	t.Run("lists remote branches including the symbolic origin/HEAD", func(t *testing.T) {
		r := refs(t, repo)
		if got := namesOf(r.Remotes); !reflect.DeepEqual(got, []string{"origin/HEAD", "origin/main"}) {
			t.Fatalf("remotes %q", got)
		}
		if h := r.Remotes[0]; h.Remote != "origin" || !h.IsSymbolic || h.Target != "origin/main" {
			t.Errorf("origin/HEAD %+v", h)
		}
		if m := r.Remotes[1]; m.Remote != "origin" || m.Type != shared.RefTypeRemote || m.IsSymbolic {
			t.Errorf("origin/main %+v", m)
		}
	})

	t.Run("peels annotated tags", func(t *testing.T) {
		r := refs(t, repo)
		root := strings.TrimSpace(git(t, repo, "rev-list", "--max-parents=0", "HEAD"))
		if v1 := refByName(r.Tags, "v1.0"); !v1.Annotated || v1.SHA != root || v1.TagMessage != "Release one\n\nWith notes" {
			t.Errorf("v1.0 %+v", v1)
		}
		if light := refByName(r.Tags, "v-light"); light.Name == "" || light.Annotated || light.TagMessage != "" {
			t.Errorf("v-light %+v", light)
		}
	})

	t.Run("lists stashes with index, base and branch", func(t *testing.T) {
		r := refs(t, repo)
		if len(r.Stashes) != 2 {
			t.Fatalf("%d stashes", len(r.Stashes))
		}
		if s := r.Stashes[0]; s.Index != 0 || s.Ref != "stash@{0}" || s.Branch != "zz-local" {
			t.Errorf("stash 0 %+v", s)
		}
		s := r.Stashes[1]
		if s.Index != 1 || s.Ref != "stash@{1}" || s.Branch != "main" || s.Message != "On main: my stash" || s.Date <= 0 || s.BaseSHA != strings.TrimSpace(git(t, repo, "rev-parse", "stash@{1}^1")) {
			t.Errorf("stash 1 %+v", s)
		}
	})

	t.Run("lists submodules", func(t *testing.T) {
		sub := initTestRepo(t)
		write(t, sub, "lib.txt", "lib\n")
		commitAll(t, sub, "lib")
		host := initTestRepo(t)
		write(t, host, "x.txt", "x\n")
		commitAll(t, host, "host")
		git(t, host, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "libs/sub")
		commitAll(t, host, "add submodule")
		r := refs(t, host)
		if len(r.Submodules) != 1 {
			t.Fatalf("%d submodules", len(r.Submodules))
		}
		if s := r.Submodules[0]; s.Path != "libs/sub" || s.URL != sub || s.Status != shared.SubmoduleStatusInitialized || s.SHA == nil || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(*s.SHA) {
			t.Errorf("submodule %+v", s)
		}
		if got := refs(t, repo).Submodules; len(got) != 0 {
			t.Errorf("no submodules expected: %+v", got)
		}
	})

	t.Run("computes ahead/behind of many branches sharing an upstream in one batch", func(t *testing.T) {
		r := initTestRepo(t)
		for i := 1; i <= 5; i++ {
			write(t, r, "f.txt", itoa(int64(i))+"\n")
			commitAll(t, r, "c"+itoa(int64(i)))
		}
		git(t, r, "branch", "t1", "main~4")
		git(t, r, "branch", "t2", "main~2")
		git(t, r, "checkout", "-q", "-b", "t3")
		write(t, r, "g.txt", "ahead\n")
		commitAll(t, r, "ahead on t3")
		git(t, r, "checkout", "-q", "main")
		for _, name := range []string{"t1", "t2", "t3"} {
			git(t, r, "branch", "--set-upstream-to=main", name)
		}
		git(t, r, "branch", "s1", "main~3")
		git(t, r, "branch", "--set-upstream-to=t1", "s1")
		git(t, r, "remote", "add", "origin", "/nonexistent/adar.git")
		git(t, r, "branch", "g1")
		git(t, r, "config", "branch.g1.remote", "origin")
		git(t, r, "config", "branch.g1.merge", "refs/heads/deleted-upstream")
		got := refs(t, r)
		for _, c := range []struct {
			name, upstream string
			ahead, behind  int
			gone           bool
		}{
			{"t1", "main", 0, 4, false},
			{"t2", "main", 0, 2, false},
			{"t3", "main", 1, 0, false},
			{"s1", "t1", 1, 0, false},
			{"g1", "origin/deleted-upstream", 0, 0, true},
		} {
			br := refByName(got.Branches, c.name)
			if br.Upstream != c.upstream || !isInt(br.Ahead, c.ahead) || !isInt(br.Behind, c.behind) || br.UpstreamGone != c.gone {
				t.Errorf("%s: %+v", c.name, br)
			}
		}
		if m := refByName(got.Branches, "main"); m.Upstream != "" {
			t.Errorf("main has upstream %q", m.Upstream)
		}
	})

	t.Run("works on an unborn repository", func(t *testing.T) {
		r := refs(t, initTestRepo(t))
		if want := (shared.HeadInfo{Branch: strp("main"), Unborn: true}); !reflect.DeepEqual(r.Head, want) || len(r.Branches) != 0 || len(r.Stashes) != 0 {
			t.Errorf("got %+v", r)
		}
	})
}

func TestCommitDetailsHistoryAndBlame(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)
	repo := initTestRepo(t)
	write(t, repo, "a.txt", "line1\nline2\n")
	write(t, repo, "bin.dat", "\x00\x01\x02\x03")
	root := commitAll(t, repo, "root")
	git(t, repo, "mv", "a.txt", "b.txt")
	write(t, repo, "b.txt", "line1\nline2\nline3\n")
	second := commitAll(t, repo, "rename and extend")
	git(t, repo, "checkout", "-q", "-b", "side")
	write(t, repo, "side.txt", "side\n")
	commitAll(t, repo, "side work")
	git(t, repo, "checkout", "-q", "main")
	write(t, repo, "main.txt", "main\n")
	commitAll(t, repo, "main work")
	git(t, repo, "merge", "-q", "--no-ff", "-m", "Merge side", "side")
	merge := head(t, repo, "HEAD")
	n := func(v int) *int { return &v }

	t.Run("lists files of the root commit", func(t *testing.T) {
		d, err := b.CommitDetails(repo, root)
		must(t, err)
		if d.Commit.SHA != root || len(d.Commit.Parents) != 0 || d.Additions != 2 || d.Deletions != 0 {
			t.Errorf("got %+v", d)
		}
		want := []shared.FileChange{
			{Path: "a.txt", Status: shared.FileStatusAdded, Additions: n(2), Deletions: n(0)},
			{Path: "bin.dat", Status: shared.FileStatusAdded, Additions: n(0), Deletions: n(0), Binary: true},
		}
		if !reflect.DeepEqual(d.Files, want) {
			t.Errorf("files %+v", d.Files)
		}
	})

	t.Run("detects renames", func(t *testing.T) {
		d, err := b.CommitDetails(repo, second[:10])
		must(t, err)
		if want := []shared.FileChange{{Path: "b.txt", OldPath: "a.txt", Status: shared.FileStatusRenamed, Additions: n(1), Deletions: n(0)}}; !reflect.DeepEqual(d.Files, want) {
			t.Errorf("files %+v", d.Files)
		}
	})

	t.Run("diffs merge commits against the first parent", func(t *testing.T) {
		d, err := b.CommitDetails(repo, merge)
		must(t, err)
		var paths []string
		for _, f := range d.Files {
			paths = append(paths, f.Path)
		}
		if len(d.Commit.Parents) != 2 || !reflect.DeepEqual(paths, []string{"side.txt"}) || d.Commit.Subject != "Merge side" {
			t.Errorf("got %+v", d)
		}
	})

	t.Run("rejects unknown commits with NOT_FOUND", func(t *testing.T) {
		_, err := b.CommitDetails(repo, strings.Repeat("f", 40))
		expectCode(t, err, shared.CodeNotFound)
		_, err = b.CommitDetails(repo, "--all")
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("compares two revisions", func(t *testing.T) {
		files, err := b.CompareFiles(repo, root, merge)
		must(t, err)
		var got [][2]string
		for _, f := range files {
			got = append(got, [2]string{f.Path, string(f.Status)})
		}
		if want := [][2]string{{"b.txt", "renamed"}, {"main.txt", "added"}, {"side.txt", "added"}}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %q", got)
		}
	})

	t.Run("follows file history across a rename", func(t *testing.T) {
		history, err := b.FileHistory(repo, "b.txt", shared.FileHistoryOptions{})
		if err != nil || !reflect.DeepEqual(subjectsOf(history), []string{"rename and extend", "root"}) {
			t.Errorf("history %q, %v", subjectsOf(history), err)
		}
		if one, err := b.FileHistory(repo, "b.txt", shared.FileHistoryOptions{MaxCount: 1}); err != nil || len(one) != 1 {
			t.Errorf("max 1: %d, %v", len(one), err)
		}
		if none, err := b.FileHistory(initTestRepo(t), "x.txt", shared.FileHistoryOptions{}); err != nil || len(none) != 0 {
			t.Errorf("empty repository: %+v, %v", none, err)
		}
	})

	t.Run("blames lines to the commits that introduced them", func(t *testing.T) {
		blame, err := b.Blame(repo, "b.txt", "")
		must(t, err)
		if len(blame) != 3 {
			t.Fatalf("%d lines", len(blame))
		}
		var contents []string
		for _, l := range blame {
			contents = append(contents, l.Content)
		}
		if !reflect.DeepEqual(contents, []string{"line1", "line2", "line3"}) {
			t.Errorf("contents %q", contents)
		}
		if l := blame[0]; l.LineNo != 1 || l.SHA != root || l.Summary != "root" || l.AuthorName != "Test User" || l.AuthorEmail != "test@example.com" || l.OrigLineNo != 1 {
			t.Errorf("line 1 %+v", l)
		}
		if l := blame[2]; l.LineNo != 3 || l.SHA != second || l.Summary != "rename and extend" {
			t.Errorf("line 3 %+v", l)
		}
		if atRoot, err := b.Blame(repo, "a.txt", root); err != nil || len(atRoot) != 2 {
			t.Errorf("at root: %d, %v", len(atRoot), err)
		}
		_, err = b.Blame(repo, "nope.txt", "HEAD")
		expectCode(t, err, shared.CodeNotFound)
	})

	t.Run("returns the HEAD message", func(t *testing.T) {
		if msg, err := b.HeadMessage(repo); err != nil || msg != "Merge side" {
			t.Errorf("got %q, %v", msg, err)
		}
		if msg, err := b.HeadMessage(initTestRepo(t)); err != nil || msg != "" {
			t.Errorf("empty repository: %q, %v", msg, err)
		}
	})
}
