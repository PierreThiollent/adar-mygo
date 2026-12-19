package backend

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// Integration tests for repository lifecycle, settings, watchers, identity and the git console (lifecycle.test.ts).

func strp(s string) *string { return &s }

func TestDeriveCloneDirName(t *testing.T) {
	t.Run("derives folder names like git does", func(t *testing.T) {
		for in, want := range map[string]string{
			"https://github.com/org/repo.git":          "repo",
			"https://github.com/org/repo":              "repo",
			"https://github.com/org/repo.git/":         "repo",
			"git@github.com:org/my-repo.git":           "my-repo",
			"git@host:repo.git":                        "repo",
			"ssh://git@host:2222/org/team/project.git": "project",
			"/srv/git/local.git":                       "local",
			"/srv/git/work/.git":                       "work",
			"file:///tmp/x/bare.git":                   "bare",
			`C:\src\winrepo`:                           "winrepo",
		} {
			if got, ok := DeriveCloneDirName(in); !ok || got != want {
				t.Errorf("DeriveCloneDirName(%q) = %q, %v; want %q", in, got, ok, want)
			}
		}
		if got, ok := DeriveCloneDirName("https://"); ok {
			t.Errorf("https:// names %q", got)
		}
	})
}

func TestOpenRepo(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("opens a repo from a subdirectory or file and records it in recents", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "src/deep/file.ts", "x\n")
		sha := commitAll(t, repo, "init")
		git(t, repo, "remote", "add", "origin", "git@github.com:me/private.git")
		git(t, repo, "config", "--add", "adar.keepBranch", "pre")

		info, err := b.OpenRepo(filepath.Join(repo, "src", "deep"))
		must(t, err)
		want := shared.RepoInfo{
			Path: repo, Name: filepath.Base(repo), GitDir: filepath.Join(repo, ".git"),
			Head:         shared.HeadInfo{SHA: strp(sha), Branch: strp("main")},
			State:        shared.RepoOperationStateNone,
			Remotes:      []shared.RemoteInfo{{Name: "origin", FetchURL: "git@github.com:me/private.git", PushURL: "git@github.com:me/private.git"}},
			KeptBranches: []string{"pre"},
		}
		if !reflect.DeepEqual(info, want) {
			t.Errorf("got %+v\nwant %+v", info, want)
		}
		fromFile, err := b.OpenRepo(filepath.Join(repo, "src", "deep", "file.ts"))
		if err != nil || fromFile.Path != repo {
			t.Errorf("from a file: %+v, %v", fromFile, err)
		}
		recents, err := b.RecentRepos()
		if err != nil || len(recents) == 0 || recents[0].Path != repo || recents[0].Name != filepath.Base(repo) {
			t.Errorf("recents: %+v, %v", recents, err)
		}
		must(t, b.RemoveRecentRepo(repo))
		recents, _ = b.RecentRepos()
		if slices.ContainsFunc(recents, func(r shared.RecentRepo) bool { return r.Path == repo }) {
			t.Error("still in recents")
		}
		must(t, b.CloseRepo(repo))
	})

	t.Run("finds the repositories directly inside a folder", func(t *testing.T) {
		project := tempDir(t)
		for _, name := range []string{"landing", "api", "App"} {
			git(t, project, "init", "-q", name)
		}
		must(t, os.Mkdir(filepath.Join(project, "docs"), 0o755))
		must(t, os.Mkdir(filepath.Join(project, ".hidden"), 0o755))
		git(t, project, "init", "-q", ".hidden/repo")
		write(t, project, "notes.txt", "x")
		write(t, project, "worktree/.git", "gitdir: /elsewhere\n")
		found, err := b.FindRepositories(project)
		var want []shared.FoundRepo
		for _, name := range []string{"api", "App", "landing", "worktree"} {
			want = append(want, shared.FoundRepo{Path: filepath.Join(project, name), Name: name})
		}
		if err != nil || !reflect.DeepEqual(found, want) {
			t.Errorf("got %+v, %v; want %+v", found, err, want)
		}
		if found, err := b.FindRepositories(filepath.Join(project, "docs")); err != nil || len(found) != 0 {
			t.Errorf("docs: %+v, %v", found, err)
		}
		_, err = b.FindRepositories(filepath.Join(project, "missing"))
		expectCode(t, err, shared.CodeNotFound)
		_, err = b.FindRepositories("relative/path")
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("reports detached HEAD", func(t *testing.T) {
		repo := initTestRepo(t)
		first := commitAll(t, repo, "one")
		commitAll(t, repo, "two")
		git(t, repo, "checkout", "-q", first)
		info, err := b.RepoInfo(repo)
		if want := (shared.HeadInfo{SHA: strp(first), Detached: true}); err != nil || !reflect.DeepEqual(info.Head, want) {
			t.Errorf("head %+v, %v", info.Head, err)
		}
	})

	t.Run("opens bare repositories", func(t *testing.T) {
		base := tempDir(t)
		bare := filepath.Join(base, "b.git")
		git(t, base, "init", "-q", "--bare", bare)
		info, err := b.OpenRepo(bare)
		if err != nil || !info.IsBare || info.Path != bare {
			t.Fatalf("got %+v, %v", info, err)
		}
		st, err := b.Status(info.Path)
		if err != nil || len(st.Staged) != 0 {
			t.Errorf("status %+v, %v", st, err)
		}
		must(t, b.CloseRepo(info.Path))
	})

	t.Run("rejects folders that are not repositories", func(t *testing.T) {
		_, err := b.OpenRepo(tempDir(t))
		expectCode(t, err, shared.CodeNotARepo)
		// A missing folder is NOT_FOUND (the UI must not offer to initialise it).
		_, err = b.OpenRepo("/no/such/folder/anywhere")
		expectCode(t, err, shared.CodeNotFound)
		_, err = b.RepoInfo(tempDir(t))
		expectCode(t, err, shared.CodeNotARepo)
		_, err = b.RepoInfo("relative/path")
		expectCode(t, err, shared.CodeNotARepo)
	})

	t.Run("reports a missing repository folder as NOT_FOUND on every path", func(t *testing.T) {
		parent := tempDir(t)
		write(t, parent, "a-file", "x")
		for _, p := range []string{filepath.Join(parent, "gone"), filepath.Join(parent, "gone") + "/", filepath.Join(parent, "a-file", "sub"), "~/adar-definitely-missing-folder"} {
			_, err := b.OpenRepo(p)
			expectCode(t, err, shared.CodeNotFound)
		}
		_, err := b.RepoInfo(filepath.Join(parent, "gone"))
		expectCode(t, err, shared.CodeNotFound)

		// Opened, then moved/deleted while open: reads, writes, operation controls and file-based ops.
		repo := initTestRepo(t)
		write(t, repo, "a.txt", "a\n")
		commitAll(t, repo, "a")
		_, err = b.OpenRepo(repo)
		must(t, err)
		_, err = b.Status(repo)
		must(t, err)
		must(t, os.RemoveAll(repo))
		calls := []struct {
			name string
			call func() error
		}{
			{"openRepo", func() error { _, err := b.OpenRepo(repo); return err }},
			{"getRepoInfo", func() error { _, err := b.RepoInfo(repo); return err }},
			{"getStatus", func() error { _, err := b.Status(repo); return err }},
			{"getLog", func() error { _, err := b.Log(repo, shared.LogOptions{}); return err }},
			{"getRefs", func() error { _, err := b.Refs(repo); return err }},
			{"stageAll", func() error { return b.StageAll(repo) }},
			{"checkout", func() error { return b.Checkout(repo, "main", shared.ForceOptions{}) }},
			{"stashApply", func() error { _, err := b.StashApply(repo, 0, shared.StashApplyOptions{}); return err }},
			{"continueOperation", func() error { _, err := b.ContinueOperation(repo, shared.ContinueOptions{}); return err }},
			{"abortOperation", func() error { return b.AbortOperation(repo) }},
			{"skipOperation", func() error { _, err := b.SkipOperation(repo); return err }},
			{"addToGitignore", func() error { return b.AddToGitignore(repo, "dist/") }},
			{"getMergeMessage", func() error { _, err := b.MergeMessage(repo); return err }},
			{"runGit", func() error { _, err := b.RunGit(repo, []string{"status"}); return err }},
		}
		for _, c := range calls {
			t.Run(c.name, func(t *testing.T) {
				e := expectCode(t, c.call(), shared.CodeNotFound)
				if !regexp.MustCompile(`(?i)not found`).MatchString(e.Message) {
					t.Errorf("message %q", e.Message)
				}
			})
		}
		b.CloseRepo(repo)
	})
}

func TestInitRepo(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("creates nested folders and an unborn branch", func(t *testing.T) {
		target := filepath.Join(tempDir(t), "a", "b", "new-repo")
		info, err := b.InitRepo(target, shared.InitRepoOptions{InitialBranch: "develop"})
		if want := (shared.HeadInfo{Branch: strp("develop"), Unborn: true}); err != nil || info.Path != target || !reflect.DeepEqual(info.Head, want) {
			t.Fatalf("got %+v, %v", info, err)
		}
		if page, err := b.Log(info.Path, shared.LogOptions{}); err != nil || len(page.Commits) != 0 || page.HasMore {
			t.Errorf("log %+v, %v", page, err)
		}
		if st, err := b.Status(info.Path); err != nil || st.Branch == nil || *st.Branch != "develop" {
			t.Errorf("status %+v, %v", st, err)
		}
		must(t, b.CloseRepo(info.Path))
		def, err := b.InitRepo(filepath.Join(tempDir(t), "default"), shared.InitRepoOptions{})
		if err != nil || def.Head.Branch == nil || *def.Head.Branch != "main" {
			t.Errorf("default branch: %+v, %v", def.Head, err)
		}
		b.CloseRepo(def.Path)
		_, err = b.InitRepo(filepath.Join(tempDir(t), "bad"), shared.InitRepoOptions{InitialBranch: "bad..name"})
		expectCode(t, err, shared.CodeInvalidArgument)
	})
}

func TestCloneRepo(t *testing.T) {
	isolateGitConfig(t, false)
	b, ev, _ := newBackend(t)

	t.Run("clones a local bare repository with progress events", func(t *testing.T) {
		base := tempDir(t)
		src := filepath.Join(base, "src")
		must(t, os.Mkdir(src, 0o755))
		git(t, src, "init", "-q", "--template=", "-b", "main")
		configureRepo(t, src)
		write(t, src, "readme.md", "# hi\n")
		commitAll(t, src, "readme")
		bare := filepath.Join(base, "project.git")
		git(t, base, "clone", "-q", "--bare", src, bare)

		parent := filepath.Join(base, "clones")
		const opID = "clone-1"
		info, err := b.CloneRepo("file://"+bare, parent, shared.CloneOptions{OpID: opID})
		if err != nil || info.Path != filepath.Join(parent, "project") || info.Head.Branch == nil || *info.Head.Branch != "main" ||
			len(info.Remotes) == 0 || info.Remotes[0].Name != "origin" || info.Remotes[0].FetchURL != "file://"+bare {
			t.Fatalf("got %+v, %v", info, err)
		}
		var progress []shared.AdarEvent
		for _, e := range ev.all() {
			if e.Type == shared.EventProgress && e.OpID == opID {
				progress = append(progress, e)
			}
		}
		if len(progress) < 2 || !slices.ContainsFunc(progress, func(e shared.AdarEvent) bool { return !e.Done && e.Message != "" }) || !progress[len(progress)-1].Done {
			t.Errorf("progress: %+v", progress)
		}
		b.CloseRepo(info.Path)

		custom, err := b.CloneRepo(bare, parent, shared.CloneOptions{DirName: "custom", Depth: 1})
		if err != nil || custom.Path != filepath.Join(parent, "custom") {
			t.Fatalf("custom: %+v, %v", custom, err)
		}
		if page, err := b.Log(custom.Path, shared.LogOptions{}); err != nil || len(page.Commits) != 1 {
			t.Errorf("shallow log: %+v, %v", page, err)
		}
		b.CloseRepo(custom.Path)

		for _, c := range []struct {
			url  string
			opts shared.CloneOptions
		}{
			{bare, shared.CloneOptions{}},
			{"--upload-pack=evil", shared.CloneOptions{}},
			{bare, shared.CloneOptions{DirName: "../escape"}},
		} {
			_, err := b.CloneRepo(c.url, parent, c.opts)
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		if _, err := b.CloneRepo(filepath.Join(base, "missing.git"), parent, shared.CloneOptions{}); err == nil {
			t.Error("cloning a missing repository succeeded")
		}
	})
}

func TestSettingsViaTheBackend(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, userData := newBackend(t)

	t.Run("persists across backend instances", func(t *testing.T) {
		merged, err := b.UpdateSettings(map[string]any{"theme": "light", "graphPageSize": 500})
		if err != nil || merged.Theme != "light" || merged.GraphPageSize != 500 || merged.Zoom != 1 {
			t.Fatalf("got %+v, %v", merged, err)
		}
		second := New(Options{UserDataDir: userData, AppVersion: "0.0.0-test", Platform: fakePlatform{}, Emit: func(shared.AdarEvent) {}})
		defer second.Close()
		s, err := second.Settings()
		if err != nil || s.Theme != "light" || s.GraphPageSize != 500 {
			t.Errorf("second backend: %+v, %v", s, err)
		}
	})

	t.Run("reports app info with the git version", func(t *testing.T) {
		info, err := b.AppInfo()
		if err != nil || !regexp.MustCompile(`^\d+\.\d+`).MatchString(info.GitVersion) || info.IsElectron || info.Version != "0.0.0-test" {
			t.Errorf("got %+v, %v", info, err)
		}
	})

	t.Run("ignores unknown credential answers", func(t *testing.T) {
		if err := b.AnswerCredentialRequest("unknown-id", strp("x")); err != nil {
			t.Error(err)
		}
	})
}

func TestIdentity(t *testing.T) {
	cfg := isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("reads local and global identities with their scope", func(t *testing.T) {
		repo := initTestRepo(t)
		if got, err := b.Identity(repo); err != nil || got != (shared.Identity{Name: "Test User", Email: "test@example.com", Scope: shared.ScopeLocal}) {
			t.Errorf("local: %+v, %v", got, err)
		}
		if got, err := b.Identity(""); err != nil || got != (shared.Identity{Scope: shared.ScopeNone}) {
			t.Errorf("none: %+v, %v", got, err)
		}
		must(t, os.WriteFile(cfg, []byte("[user]\n\tname = Global Person\n\temail = global@example.com\n"), 0o644))
		global := shared.Identity{Name: "Global Person", Email: "global@example.com", Scope: shared.ScopeGlobal}
		if got, err := b.Identity(""); err != nil || got != global {
			t.Errorf("global: %+v, %v", got, err)
		}
		other := initTestRepo(t)
		git(t, other, "config", "--unset", "user.name")
		git(t, other, "config", "--unset", "user.email")
		if got, err := b.Identity(other); err != nil || got != global {
			t.Errorf("a repository without its own: %+v, %v", got, err)
		}
	})
}

func TestRunGitConsole(t *testing.T) {
	isolateGitConfig(t, false)
	b, _, _ := newBackend(t)

	t.Run("runs console commands without throwing on failure", func(t *testing.T) {
		repo := initTestRepo(t)
		commitAll(t, repo, "one")
		ok, err := b.RunGit(repo, []string{"git", "log", "--format=%s"})
		if err != nil || ok != (shared.GitCommandResult{Stdout: "one\n"}) {
			t.Errorf("log: %+v, %v", ok, err)
		}
		bad, err := b.RunGit(repo, []string{"checkout", "no-such-branch"})
		if err != nil || bad.Code == 0 || !strings.Contains(bad.Stderr, "no-such-branch") {
			t.Errorf("a failing command: %+v, %v", bad, err)
		}
		_, err = b.RunGit(repo, nil)
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.RunGit(tempDir(t), []string{"status"})
		expectCode(t, err, shared.CodeNotARepo)
	})
}

func TestWatcher(t *testing.T) {
	if testing.Short() {
		t.Skip("watches files for seconds")
	}
	isolateGitConfig(t, false)
	b, ev, _ := newBackend(t)

	t.Run("emits repo-changed for worktree edits and new branches", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, "a.txt", "a\n")
		commitAll(t, repo, "init")
		info, err := b.OpenRepo(repo)
		must(t, err)
		changed := func(scope string, from int) (int, bool) {
			n, seen := 0, false
			for _, e := range ev.all() {
				if e.Type != shared.EventRepoChanged || e.RepoPath != info.Path {
					continue
				}
				if n >= from && slices.Contains(e.Scopes, shared.RepoChangeScope(scope)) {
					seen = true
				}
				n++
			}
			return n, seen
		}
		before, _ := changed("", 0)

		// A polling-only host may include the first edit in its baseline. Keep editing until observed.
		revision := 0
		seen := waitFor(func() bool {
			revision++
			write(t, repo, "a.txt", "revision "+itoa(int64(revision))+"\n")
			_, ok := changed("worktree", before)
			return ok
		}, 15*time.Second)
		if !seen {
			t.Fatal("no worktree change")
		}

		mark, _ := changed("", 0)
		git(t, repo, "branch", "feature/new")
		if !waitFor(func() bool { _, ok := changed("refs", mark); return ok }, 8*time.Second) {
			t.Error("no refs change")
		}
		mark2, _ := changed("", 0)
		git(t, repo, "add", "a.txt")
		if !waitFor(func() bool { _, ok := changed("index", mark2); return ok }, 8*time.Second) {
			t.Error("no index change")
		}
		must(t, b.CloseRepo(info.Path))
	})
}
