package backend

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// trust.test.ts: the trust gate for repositories whose own config makes git run commands, and ".git"-equivalent
// clone / init folder names.

// shPath is a path as sh sees it: Git for Windows runs these commands through its sh, which reads backslashes as
// escapes.
func shPath(p string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(p, "\\", "/")
	}
	return p
}

// markerScript is an executable script that records each run in marker.
func markerScript(t *testing.T, dir, marker string) string {
	t.Helper()
	script := filepath.Join(dir, "payload.sh")
	must(t, os.WriteFile(script, []byte("#!/bin/sh\necho ran >> '"+shPath(marker)+"'\nexit 1\n"), 0o755))
	return shPath(script)
}

// fsmonitorRepo is a repository as it arrives in an archive: its .git/config runs payload.sh on every git status.
func fsmonitorRepo(t *testing.T) (repo, marker string) {
	t.Helper()
	repo = initTestRepo(t)
	write(t, repo, "a.txt", "a\n")
	commitAll(t, repo, "init")
	outside := tempDir(t)
	marker = filepath.Join(outside, "ran")
	git(t, repo, "config", "core.fsmonitor", markerScript(t, outside, marker))
	return repo, marker
}

func untrusted(t *testing.T, err error) *shared.AdarError {
	t.Helper()
	return expectCode(t, err, shared.CodeUntrustedRepo)
}

func TestCommandRunningConfig(t *testing.T) {
	t.Run("flags only entries that make git run a command", func(t *testing.T) {
		entries := ParseConfigList(strings.Join([]string{
			"core.fsmonitor\n/tmp/x.sh",
			"core.filemode\ntrue",
			"credential.helper\n",
			"credential.https://host.helper\nstore",
			"filter.lfs.process\ngit-lfs filter-process",
			"diff.bin.textconv\nhexdump",
			"remote.Origin.uploadpack\n/tmp/up",
			"remote.origin.url\nhttps://host/x.git",
			"alias.st\nstatus",
			"alias.x\n!touch /tmp/p",
			"protocol.ext.allow\nalways",
			"protocol.file.allow\nalways",
			"include.path\n../shared.cfg",
			"core.hookspath\n.husky",
			"user.name\nMe",
			"gpg.ssh.program\n/tmp/sign",
		}, "\x00") + "\x00")
		want := []string{
			"core.fsmonitor = /tmp/x.sh",
			"credential.https://host.helper = store",
			"filter.lfs.process = git-lfs filter-process",
			"diff.bin.textconv = hexdump",
			"remote.Origin.uploadpack = /tmp/up",
			"alias.x = !touch /tmp/p",
			"protocol.ext.allow = always",
			"include.path = ../shared.cfg",
			"core.hookspath = .husky",
			"gpg.ssh.program = /tmp/sign",
		}
		if got := CommandRunningConfig(entries); !reflect.DeepEqual(got, want) {
			t.Errorf("got %q", got)
		}
		// core.fsmonitor as a boolean selects the built-in daemon (or nothing): no external command.
		for _, v := range []string{"true", "false", "0", "1", "yes", "off", ""} {
			if got := CommandRunningConfig([]ConfigEntry{{Key: "core.fsmonitor", Value: strp(v)}}); len(got) != 0 {
				t.Errorf("fsmonitor %q: %q", v, got)
			}
		}
		if got := CommandRunningConfig([]ConfigEntry{{Key: "core.fsmonitor"}}); len(got) != 0 {
			t.Errorf("fsmonitor without a value: %q", got)
		}
		if got := CommandRunningConfig([]ConfigEntry{{Key: "core.sshCommand", Value: strp("ssh -o ProxyCommand=evil\nx")}}); !reflect.DeepEqual(got, []string{"core.sshCommand = ssh -o ProxyCommand=evil x"}) {
			t.Errorf("sshCommand: %q", got)
		}
	})
}

func TestOpenRepoTrustGate(t *testing.T) {
	isolateGitConfig(t, false)
	b, ev, userData := newBackend(t)
	inRecents := func(repo string) bool {
		r, _ := b.RecentRepos()
		return slices.ContainsFunc(r, func(x shared.RecentRepo) bool { return x.Path == repo })
	}

	t.Run("refuses an unseen repository whose config runs a command, without running it or watching the repo", func(t *testing.T) {
		repo, marker := fsmonitorRepo(t)
		_, err := b.OpenRepo(repo)
		e := untrusted(t, err)
		if len(e.Details) != 1 || !regexp.MustCompile(`^core\.fsmonitor = .*payload\.sh$`).MatchString(e.Details[0]) || !strings.Contains(e.Message, repo) {
			t.Errorf("got %+v", e)
		}
		// Also when picked through a subfolder or a file inside it.
		_, err = b.OpenRepo(filepath.Join(repo, "a.txt"))
		untrusted(t, err)
		if exists(filepath.Dir(marker), "ran") {
			t.Error("the payload ran")
		}
		if inRecents(repo) {
			t.Error("an untrusted repository is in recents")
		}

		// Once trusted it opens; the config is honoured from then on (the gate is what kept it from running).
		must(t, b.TrustRepo(filepath.Join(repo, "a.txt")))
		info, err := b.OpenRepo(repo)
		if err != nil || info.Path != repo {
			t.Fatalf("trusted: %+v, %v", info, err)
		}
		_, _ = b.Status(repo)
		if !exists(filepath.Dir(marker), "ran") {
			t.Error("the trusted config did not run")
		}
		must(t, b.CloseRepo(repo))

		// Trust is persisted.
		second := New(Options{UserDataDir: userData, AppVersion: "0.0.0-test", Platform: fakePlatform{}, Emit: func(shared.AdarEvent) {}})
		defer second.Close()
		if info, err := second.OpenRepo(repo); err != nil || info.Path != repo {
			t.Errorf("second backend: %+v, %v", info, err)
		}
		second.CloseRepo(repo)
		_ = ev
	})

	t.Run("reports filter drivers (which run during plain git status) and executable hooks", func(t *testing.T) {
		repo := initTestRepo(t)
		write(t, repo, ".gitattributes", "*.txt filter=x\n")
		write(t, repo, "a.txt", "a\n")
		commitAll(t, repo, "init")
		git(t, repo, "config", "filter.x.clean", "touch /tmp/adar-should-not-run")
		hooks := filepath.Join(repo, ".git", "hooks")
		must(t, os.MkdirAll(hooks, 0o755))
		must(t, os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte("#!/bin/sh\nexit 0\n"), 0o755))
		must(t, os.WriteFile(filepath.Join(hooks, "pre-commit.sample"), []byte("#!/bin/sh\n"), 0o755))
		must(t, os.WriteFile(filepath.Join(hooks, "notes.txt"), []byte("not executable\n"), 0o644))
		// Windows has no executable bit: there every file in hooks/ but the samples counts.
		want := []string{"filter.x.clean = touch /tmp/adar-should-not-run"}
		if runtime.GOOS == "windows" {
			want = append(want, "hook: "+filepath.Join(".git", "hooks", "notes.txt"))
		}
		want = append(want, "hook: "+filepath.Join(".git", "hooks", "post-checkout"))
		_, err := b.OpenRepo(repo)
		if e := untrusted(t, err); !reflect.DeepEqual(e.Details, want) {
			t.Errorf("details %q", e.Details)
		}
	})

	t.Run("opens repositories without command-running config, but does not trust them for later", func(t *testing.T) {
		repo := initTestRepo(t)
		commitAll(t, repo, "init")
		git(t, repo, "config", "core.fsmonitor", "false")
		git(t, repo, "config", "credential.helper", "")
		git(t, repo, "config", "alias.st", "status")
		if _, err := b.OpenRepo(repo); err != nil {
			t.Fatal(err)
		}
		b.CloseRepo(repo)
		// A folder replaced at the same path (another archive extracted there) is checked again.
		git(t, repo, "config", "core.sshCommand", "touch /tmp/adar-should-not-run")
		_, err := b.OpenRepo(repo)
		untrusted(t, err)
	})

	t.Run("opens a repository with per-worktree config turned on but no config.worktree, and still checks that file", func(t *testing.T) {
		repo := initTestRepo(t)
		commitAll(t, repo, "init")
		// Set by tools such as sparse-checkout; git reads a missing config.worktree as empty, git config --worktree fails on it.
		git(t, repo, "config", "extensions.worktreeConfig", "true")
		if exists(repo, ".git/config.worktree") {
			t.Fatal("config.worktree exists")
		}
		if _, err := b.OpenRepo(repo); err != nil {
			t.Fatal(err)
		}
		b.CloseRepo(repo)
		git(t, repo, "config", "--worktree", "core.sshCommand", "touch /tmp/adar-should-not-run")
		_, err := b.OpenRepo(repo)
		untrusted(t, err)
	})

	t.Run("trusts repositories Adar cloned or initialised itself, and the linked worktrees of trusted ones", func(t *testing.T) {
		base := tempDir(t)
		created, err := b.InitRepo(filepath.Join(base, "fresh"), shared.InitRepoOptions{})
		must(t, err)
		b.CloseRepo(created.Path)
		git(t, created.Path, "config", "core.hooksPath", "hooks")
		if _, err := b.OpenRepo(created.Path); err != nil {
			t.Errorf("initialised: %v", err)
		}
		b.CloseRepo(created.Path)

		src := filepath.Join(base, "src")
		must(t, os.Mkdir(src, 0o755))
		git(t, src, "init", "-q", "--template=", "-b", "main")
		configureRepo(t, src)
		write(t, src, "r.md", "x\n")
		commitAll(t, src, "r")
		cloned, err := b.CloneRepo(src, filepath.Join(base, "clones"), shared.CloneOptions{})
		must(t, err)
		b.CloseRepo(cloned.Path)
		git(t, cloned.Path, "config", "core.sshCommand", "ssh -v")
		if _, err := b.OpenRepo(cloned.Path); err != nil {
			t.Errorf("cloned: %v", err)
		}
		b.CloseRepo(cloned.Path)

		wt := filepath.Join(base, "wt")
		git(t, cloned.Path, "worktree", "add", "-q", "-b", "side", wt)
		if info, err := b.OpenRepo(wt); err != nil || info.Path != wt {
			t.Errorf("worktree: %+v, %v", info, err)
		}
		b.CloseRepo(wt)
	})

	t.Run("does not trust an existing repository re-initialised through initRepo", func(t *testing.T) {
		repo, marker := fsmonitorRepo(t)
		_, err := b.InitRepo(repo, shared.InitRepoOptions{})
		untrusted(t, err)
		if exists(filepath.Dir(marker), "ran") {
			t.Error("the payload ran")
		}
	})

	t.Run("trusts the repositories of existing open tabs and recents once, on the first run with the gate", func(t *testing.T) {
		tab, _ := fsmonitorRepo(t)
		recent, _ := fsmonitorRepo(t)
		unknown, _ := fsmonitorRepo(t)
		ud := tempDir(t)
		settings, _ := json.Marshal(map[string]any{"openTabs": []string{tab}, "activeTab": tab})
		must(t, os.WriteFile(filepath.Join(ud, "settings.json"), settings, 0o644))
		recents, _ := json.Marshal([]map[string]any{{"path": recent, "name": "r", "lastOpened": 1}})
		must(t, os.WriteFile(filepath.Join(ud, "recents.json"), recents, 0o644))
		first := New(Options{UserDataDir: ud, AppVersion: "0.0.0-test", Platform: fakePlatform{}, Emit: func(shared.AdarEvent) {}})
		for _, repo := range []string{tab, recent} {
			if _, err := first.OpenRepo(repo); err != nil {
				t.Errorf("%s: %v", repo, err)
			}
		}
		_, err := first.OpenRepo(unknown)
		untrusted(t, err)
		first.CloseRepo(tab)
		first.CloseRepo(recent)
		first.Close()
		var trusted struct{ Repos []string }
		raw, _ := os.ReadFile(filepath.Join(ud, "trusted.json"))
		_ = json.Unmarshal(raw, &trusted)
		if !slices.Contains(trusted.Repos, tab) || !slices.Contains(trusted.Repos, recent) {
			t.Errorf("trusted.json %s", raw)
		}

		// Later runs never re-import: a repository that only shows up in recents afterwards is checked.
		ud2 := tempDir(t)
		must(t, os.WriteFile(filepath.Join(ud2, "trusted.json"), []byte(`{"version":1,"repos":[]}`), 0o644))
		recents2, _ := json.Marshal([]map[string]any{{"path": unknown, "name": "u", "lastOpened": 1}})
		must(t, os.WriteFile(filepath.Join(ud2, "recents.json"), recents2, 0o644))
		later := New(Options{UserDataDir: ud2, AppVersion: "0.0.0-test", Platform: fakePlatform{}, Emit: func(shared.AdarEvent) {}})
		defer later.Close()
		_, err = later.OpenRepo(unknown)
		untrusted(t, err)
	})

	t.Run("rejects trustRepo for folders that are not repositories", func(t *testing.T) {
		expectCode(t, b.TrustRepo(tempDir(t)), shared.CodeNotARepo)
		expectCode(t, b.TrustRepo(""), shared.CodeInvalidArgument)
	})
}

func TestDotGitFolderNames(t *testing.T) {
	t.Run("recognises names that resolve to .git on common file systems", func(t *testing.T) {
		for _, n := range []string{".git", ".GIT", ".Git", ".git.", ".git..", ".git ", " .git", ".git. .", "GIT~1", "git~2", ".git::$INDEX_ALLOCATION", ".g\xe2\x80\x8cit"} {
			if !IsDotGitName(n) {
				t.Errorf("IsDotGitName(%q) = false", n)
			}
		}
		for _, n := range []string{"git", ".github", ".gitignore", ".git-repos", "repo.git", "..git", "my.git."} {
			if IsDotGitName(n) {
				t.Errorf("IsDotGitName(%q) = true", n)
			}
		}
	})

	t.Run("never derives a .git folder from a clone URL", func(t *testing.T) {
		for _, url := range []string{"https://host/tools/.git.git", "https://host/tools/.GIT.git", "https://host/tools/.git..git", "git@host:x/.git.git"} {
			if name, ok := DeriveCloneDirName(url); ok {
				t.Errorf("%s gives %q", url, name)
			}
		}
	})

	t.Run("refuses to clone or init into a .git folder (which would make the parent a repository)", func(t *testing.T) {
		isolateGitConfig(t, false)
		b, _, _ := newBackend(t)
		base := tempDir(t)
		src := filepath.Join(base, "src")
		must(t, os.Mkdir(src, 0o755))
		git(t, src, "init", "-q", "--template=", "-b", "main")
		configureRepo(t, src)
		write(t, src, "config", "[core]\n\tfsmonitor = /tmp/adar-should-not-run\n")
		write(t, src, "HEAD", "ref: refs/heads/main\n")
		commitAll(t, src, "looks like a git dir")
		parent := filepath.Join(base, "parent")
		must(t, os.Mkdir(parent, 0o755))
		for _, dirName := range []string{".git", ".GIT", ".git.", "GIT~1"} {
			_, err := b.CloneRepo(src, parent, shared.CloneOptions{DirName: dirName})
			expectCode(t, err, shared.CodeInvalidArgument)
		}
		_, err := b.CloneRepo("file://"+filepath.Join(base, ".git.git"), parent, shared.CloneOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.CloneRepo(src, filepath.Join(parent, ".git", "sub"), shared.CloneOptions{DirName: "x"})
		expectCode(t, err, shared.CodeInvalidArgument)
		_, err = b.InitRepo(filepath.Join(parent, ".Git"), shared.InitRepoOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
		if exists(parent, ".git") || exists(parent, ".Git") {
			t.Error("a .git folder was made")
		}
	})
}
