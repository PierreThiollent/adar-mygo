package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// remotes.test.ts: tags, fetch / pull / push, remotes and config.

func remoteHead(t *testing.T, origin, ref string) string {
	t.Helper()
	return strings.TrimSpace(git(t, origin, "rev-parse", ref))
}

func TestTags(t *testing.T) {
	isolateGitConfig(t, true)
	b, _, _ := newBackend(t)

	t.Run("creates lightweight and annotated tags, pushes and deletes them remotely", func(t *testing.T) {
		origin, repo, _ := cloneSetup(t)
		sha := head(t, repo, "HEAD")
		must(t, b.CreateTag(repo, "v1.0", sha, shared.CreateTagOptions{}))
		if typ := strings.TrimSpace(git(t, repo, "cat-file", "-t", "v1.0")); typ != "commit" {
			t.Errorf("v1.0 is a %s", typ)
		}
		must(t, b.CreateTag(repo, "v2.0", sha, shared.CreateTagOptions{Message: "Release 2\n\n#notes"}))
		if typ := strings.TrimSpace(git(t, repo, "cat-file", "-t", "v2.0")); typ != "tag" {
			t.Errorf("v2.0 is a %s", typ)
		}
		if msg := strings.TrimSpace(git(t, repo, "tag", "-l", "--format=%(contents)", "v2.0")); msg != "Release 2\n\n#notes" {
			t.Errorf("message %q", msg)
		}
		expectCode(t, b.CreateTag(repo, "v1.0", sha, shared.CreateTagOptions{}), shared.CodeInvalidArgument)
		expectCode(t, b.CreateTag(repo, "-bad", sha, shared.CreateTagOptions{}), shared.CodeInvalidArgument)

		must(t, b.PushTag(repo, "origin", "v2.0"))
		if tags := strings.TrimSpace(git(t, origin, "tag", "-l")); tags != "v2.0" {
			t.Errorf("origin tags %q", tags)
		}
		must(t, b.DeleteRemoteTag(repo, "origin", "v2.0"))
		if tags := strings.TrimSpace(git(t, origin, "tag", "-l")); tags != "" {
			t.Errorf("origin tags %q", tags)
		}
		must(t, b.DeleteTag(repo, "v1.0"))
		if tags := strings.TrimSpace(git(t, repo, "tag", "-l")); tags != "v2.0" {
			t.Errorf("tags %q", tags)
		}
	})
}

func TestFetchPullPush(t *testing.T) {
	isolateGitConfig(t, true)
	b, ev, _ := newBackend(t)

	t.Run("treats fetching a repository without remotes as a no-op", func(t *testing.T) {
		local := initRepo(t)
		commitFile(t, local, "a.txt", "a\n", "init")
		must(t, b.Fetch(local, shared.FetchOptions{}))
		must(t, b.Fetch(local, shared.FetchOptions{All: true, Prune: true}))
		expectCode(t, b.Fetch(local, shared.FetchOptions{Remote: "origin"}), shared.CodeGitFailed)
	})

	t.Run("fetches with progress events and prunes", func(t *testing.T) {
		_, repo, clone := cloneSetup(t)
		other := clone()
		git(t, other, "checkout", "-q", "-b", "gone")
		commitFile(t, other, "x.txt", "x\n", "x")
		git(t, other, "push", "-q", "origin", "gone")

		must(t, b.Fetch(repo, shared.FetchOptions{OpID: "f1"}))
		if !strings.Contains(git(t, repo, "branch", "-r"), "origin/gone") {
			t.Error("not fetched")
		}
		if !slices.ContainsFunc(ev.all(), func(e shared.AdarEvent) bool { return e.Type == shared.EventProgress && e.OpID == "f1" && e.Done }) {
			t.Error("no progress done event")
		}
		git(t, other, "push", "-q", "origin", "--delete", "gone")
		must(t, b.Fetch(repo, shared.FetchOptions{All: true, Prune: true}))
		if strings.Contains(git(t, repo, "branch", "-r"), "origin/gone") {
			t.Error("not pruned")
		}
		must(t, b.Fetch(repo, shared.FetchOptions{Remote: "origin"}))
	})

	t.Run("pulls fast-forward, reports divergence, and merges or rebases on request", func(t *testing.T) {
		_, repo, clone := cloneSetup(t)
		other := clone()
		commitFile(t, other, "remote1.txt", "1\n", "remote one")
		git(t, other, "push", "-q", "origin", "main")

		ff, err := b.Pull(repo, shared.PullOptions{Mode: shared.PullFFOnly})
		opIs(t, "ff", ff, err, true, nil, shared.RepoOperationStateNone)
		if subjects(t, repo, "HEAD")[0] != "remote one" {
			t.Error("not pulled")
		}
		if again, err := b.Pull(repo, shared.PullOptions{}); err != nil || !regexp.MustCompile(`(?i)up to date`).MatchString(again.Message) {
			t.Errorf("again %+v, %v", again, err)
		}
		commitFile(t, other, "remote2.txt", "2\n", "remote two")
		git(t, other, "push", "-q", "origin", "main")
		commitFile(t, repo, "local.txt", "l\n", "local one")

		diverged, err := b.Pull(repo, shared.PullOptions{Mode: shared.PullFFOnly})
		if err != nil || diverged.OK || len(diverged.Conflicts) != 0 || !regexp.MustCompile(`(?i)not possible to fast-forward|diverg`).MatchString(diverged.Message) {
			t.Errorf("diverged %+v, %v", diverged, err)
		}
		rebased, err := b.Pull(repo, shared.PullOptions{Mode: shared.PullRebase})
		opIs(t, "rebase", rebased, err, true, nil, shared.RepoOperationStateNone)
		if got := subjects(t, repo, "HEAD")[:2]; !slices.Equal(got, []string{"local one", "remote two"}) {
			t.Errorf("subjects %q", got)
		}
		commitFile(t, other, "remote3.txt", "3\n", "remote three")
		git(t, other, "push", "-q", "origin", "main")
		commitFile(t, repo, "local2.txt", "l\n", "local two")
		merged, err := b.Pull(repo, shared.PullOptions{Mode: shared.PullMerge})
		opIs(t, "merge", merged, err, true, nil, "")
		if parentsOf(t, repo) != 2 {
			t.Error("no merge commit")
		}
	})

	t.Run("returns conflicts from a pull", func(t *testing.T) {
		_, repo, clone := cloneSetup(t)
		other := clone()
		commitFile(t, other, "README.md", "remote\n", "remote edit")
		git(t, other, "push", "-q", "origin", "main")
		commitFile(t, repo, "README.md", "local\n", "local edit")
		res, err := b.Pull(repo, shared.PullOptions{Mode: shared.PullMerge})
		opIs(t, "pull", res, err, false, []string{"README.md"}, shared.RepoOperationStateMerge)
		v, err := b.ConflictVersions(repo, "README.md")
		if err != nil || v.OursLabel != "main" || v.TheirsLabel != "origin/main" || deref(v.Ours) != "local\n" || deref(v.Theirs) != "remote\n" {
			t.Errorf("versions %+v, %v", v, err)
		}
		b.AbortOperation(repo)
	})

	t.Run("requires an upstream and a branch to pull", func(t *testing.T) {
		_, repo, _ := cloneSetup(t)
		git(t, repo, "checkout", "-q", "-b", "no-upstream")
		_, err := b.Pull(repo, shared.PullOptions{})
		if e := expectCode(t, err, shared.CodeInvalidArgument); e.Message != "no-upstream has no upstream" {
			t.Errorf("message %q", e.Message)
		}
		git(t, repo, "checkout", "-q", "--detach")
		_, err = b.Pull(repo, shared.PullOptions{})
		expectCode(t, err, shared.CodeInvalidArgument)
	})

	t.Run("pushes with upstream setup, rejects non-fast-forwards and force-pushes with lease", func(t *testing.T) {
		origin, repo, clone := cloneSetup(t)
		git(t, repo, "checkout", "-q", "-b", "feature")
		commitFile(t, repo, "f.txt", "f\n", "feature")
		must(t, b.Push(repo, shared.PushOptions{SetUpstream: true, RemoteBranch: "feature-remote"}))
		if remoteHead(t, origin, "refs/heads/feature-remote") != head(t, repo, "HEAD") || strings.TrimSpace(git(t, repo, "rev-parse", "--abbrev-ref", "feature@{upstream}")) != "origin/feature-remote" {
			t.Error("upstream push")
		}
		// Subsequent pushes go to the upstream branch name.
		commitFile(t, repo, "f2.txt", "f\n", "feature 2")
		must(t, b.Push(repo, shared.PushOptions{}))
		if remoteHead(t, origin, "refs/heads/feature-remote") != head(t, repo, "HEAD") {
			t.Error("second push")
		}
		// Someone else pushes to main → our push of main is rejected.
		other := clone()
		commitFile(t, other, "o.txt", "o\n", "other main")
		git(t, other, "push", "-q", "origin", "main")
		git(t, repo, "checkout", "-q", "main")
		commitFile(t, repo, "mine.txt", "m\n", "my main")
		if e := expectCode(t, b.Push(repo, shared.PushOptions{}), shared.CodeGitFailed); !strings.Contains(e.Stderr, "rejected") {
			t.Errorf("stderr %q", e.Stderr)
		}
		// The lease is stale until we fetch. Fetching alone does not satisfy it either: the fetched commit was
		// never part of our main (push.useForceIfIncludes), so it would be overwritten unseen.
		theirs := remoteHead(t, origin, "refs/heads/main")
		lease := shared.PushOptions{Force: shared.ForcePushWithLease}
		expectCode(t, b.Push(repo, lease), shared.CodeGitFailed)
		git(t, repo, "fetch", "-q")
		expectCode(t, b.Push(repo, lease), shared.CodeGitFailed)
		if remoteHead(t, origin, "refs/heads/main") != theirs {
			t.Error("overwritten")
		}
		// Once main has contained it (merged, then deliberately dropped again), the lease passes.
		git(t, repo, "merge", "-q", "--no-edit", "origin/main")
		git(t, repo, "reset", "-q", "--hard", "HEAD~1")
		must(t, b.Push(repo, lease))
		if remoteHead(t, origin, "refs/heads/main") != head(t, repo, "HEAD") {
			t.Error("lease push")
		}
	})

	t.Run("force-with-lease never overwrites commits that only a background fetch brought in", func(t *testing.T) {
		origin, repo, clone := cloneSetup(t)
		commitFile(t, repo, "mine.txt", "m\n", "mine")
		must(t, b.Push(repo, shared.PushOptions{}))
		lease := shared.PushOptions{Force: shared.ForcePushWithLease}
		// Rewriting our own pushed commit and force pushing it is the normal case.
		git(t, repo, "commit", "-q", "--amend", "-m", "mine (amended)")
		must(t, b.Push(repo, lease))
		if remoteHead(t, origin, "refs/heads/main") != head(t, repo, "HEAD") {
			t.Error("amend push")
		}
		// A coworker pushes; auto-fetch silently moves origin/main to their commit; we amend again.
		other := clone()
		commitFile(t, other, "o.txt", "o\n", "coworker")
		git(t, other, "push", "-q", "origin", "main")
		coworker := head(t, other, "HEAD")
		git(t, repo, "commit", "-q", "--amend", "-m", "mine (amended twice)")
		must(t, b.Fetch(repo, shared.FetchOptions{All: true, Prune: true}))
		if head(t, repo, "origin/main") != coworker {
			t.Fatal("not fetched")
		}
		e := expectCode(t, b.Push(repo, lease), shared.CodeGitFailed)
		if !strings.Contains(e.Message, "Force push refused: origin/main has commits your local main has never contained") || remoteHead(t, origin, "refs/heads/main") != coworker {
			t.Errorf("message %q", e.Message)
		}
	})

	t.Run("force-with-lease works in a fresh clone, whose remote-tracking refs have no reflog yet", func(t *testing.T) {
		origin, repo, clone := cloneSetup(t)
		reflog := filepath.Join(repo, ".git", "logs", "refs", "remotes", "origin", "main")
		if _, err := os.Stat(reflog); err == nil {
			t.Fatal("a reflog already")
		}
		lease := shared.PushOptions{Force: shared.ForcePushWithLease}
		git(t, repo, "commit", "-q", "--amend", "--only", "-m", "Initial commit (reworded)")
		must(t, b.Push(repo, lease))
		if remoteHead(t, origin, "refs/heads/main") != head(t, repo, "HEAD") {
			t.Error("reworded push")
		}
		// Without that reflog the check is done by hand, and still protects commits main never contained.
		other := clone()
		commitFile(t, other, "o.txt", "o\n", "coworker")
		git(t, other, "push", "-q", "origin", "main")
		coworker := head(t, other, "HEAD")
		git(t, repo, "fetch", "-q")
		os.Remove(reflog)
		git(t, repo, "commit", "-q", "--amend", "--only", "-m", "Initial commit (reworded twice)")
		e := expectCode(t, b.Push(repo, lease), shared.CodeGitFailed)
		if !strings.Contains(e.Message, "Force push refused: origin/main has commits your local main has never contained") || remoteHead(t, origin, "refs/heads/main") != coworker {
			t.Errorf("message %q", e.Message)
		}
	})

	t.Run("force-with-lease also works once gc has emptied the remote-tracking reflog, with signatures shown in logs", func(t *testing.T) {
		if _, err := exec.LookPath("ssh-keygen"); err != nil {
			t.Skip("no ssh-keygen")
		}
		origin, repo, _ := cloneSetup(t)
		// Signed commits + log.showSignature: git log prints verification lines between the shas.
		key := filepath.Join(tempDir(t), "id")
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v %s", err, out)
		}
		for _, kv := range [][2]string{{"gpg.format", "ssh"}, {"user.signingkey", key}, {"commit.gpgSign", "true"}, {"log.showSignature", "true"}} {
			git(t, repo, "config", kv[0], kv[1])
		}
		commitFile(t, repo, "a.txt", "a\n", "A")
		must(t, b.Push(repo, shared.PushOptions{}))
		commitFile(t, repo, "b.txt", "b\n", "B")
		if !regexp.MustCompile(`(?i)signature`).MatchString(git(t, repo, "log", "-g", "--format=%H", "main")) {
			t.Error("no signature lines")
		}
		git(t, repo, "reflog", "expire", "--expire=now", "refs/remotes/origin/main") // what gc does after 90 days
		if fi, err := os.Stat(filepath.Join(repo, ".git", "logs", "refs", "remotes", "origin", "main")); err != nil || fi.Size() != 0 {
			t.Errorf("reflog not empty: %v", err)
		}
		git(t, repo, "rebase", "-q", "--force-rebase", "HEAD~2") // rewrites the pushed A
		must(t, b.Push(repo, shared.PushOptions{Force: shared.ForcePushWithLease}))
		if remoteHead(t, origin, "refs/heads/main") != head(t, repo, "HEAD") {
			t.Error("lease push")
		}
	})

	t.Run("validates push arguments", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		expectCode(t, b.Push(dir, shared.PushOptions{}), shared.CodeInvalidArgument) // no remotes
		git(t, dir, "checkout", "-q", "--detach")
		expectCode(t, b.Push(dir, shared.PushOptions{}), shared.CodeInvalidArgument) // detached
		expectCode(t, b.Push(dir, shared.PushOptions{Branch: "main", Remote: "--exec=evil"}), shared.CodeInvalidArgument)
	})

	t.Run("pushes tags with followTags and deletes remote branches", func(t *testing.T) {
		origin, repo, _ := cloneSetup(t)
		commitFile(t, repo, "a.txt", "a\n", "tagged")
		git(t, repo, "tag", "-a", "-m", "v", "v3")
		must(t, b.Push(repo, shared.PushOptions{Tags: true}))
		if tags := strings.TrimSpace(git(t, origin, "tag", "-l")); tags != "v3" {
			t.Errorf("origin tags %q", tags)
		}
		git(t, repo, "push", "-q", "origin", "main:to-delete")
		must(t, b.DeleteRemoteBranch(repo, "origin", "to-delete"))
		if br := strings.TrimSpace(git(t, origin, "branch", "--list", "to-delete")); br != "" {
			t.Errorf("still there: %q", br)
		}
	})
}

func TestRemotesAndConfig(t *testing.T) {
	cfg := isolateGitConfig(t, true)
	b, _, _ := newBackend(t)
	kept := func(t *testing.T, dir string) []string {
		t.Helper()
		info, err := b.RepoInfo(dir)
		must(t, err)
		return info.KeptBranches
	}

	t.Run("adds, renames, re-points and removes remotes", func(t *testing.T) {
		dir := initRepo(t)
		other := filepath.Join(tempDir(t), "other.git")
		must(t, b.AddRemote(dir, "upstream", "https://example.com/a.git"))
		if url := strings.TrimSpace(git(t, dir, "remote", "get-url", "upstream")); url != "https://example.com/a.git" {
			t.Errorf("url %s", url)
		}
		expectCode(t, b.AddRemote(dir, "upstream", "https://example.com/b.git"), shared.CodeInvalidArgument)
		expectCode(t, b.AddRemote(dir, "x", "--upload-pack=touch /tmp/pwned"), shared.CodeInvalidArgument)
		expectCode(t, b.AddRemote(dir, "bad name", "https://example.com/b.git"), shared.CodeInvalidArgument)
		must(t, b.RenameRemote(dir, "upstream", "fork"))
		must(t, b.SetRemoteURL(dir, "fork", other))
		if !strings.Contains(git(t, dir, "remote", "-v"), "fork\t"+other+" (fetch)") {
			t.Error("not re-pointed")
		}
		must(t, b.RemoveRemote(dir, "fork"))
		if r := strings.TrimSpace(git(t, dir, "remote")); r != "" {
			t.Errorf("remotes %q", r)
		}
		expectCode(t, b.RemoveRemote(dir, "fork"), shared.CodeInvalidArgument)
	})

	t.Run("sets the local identity", func(t *testing.T) {
		dir := initRepo(t)
		must(t, b.SetIdentity(dir, "  Ada Lovelace ", "ada@example.com", shared.ScopeLocal))
		if n := strings.TrimSpace(git(t, dir, "config", "--local", "user.name")); n != "Ada Lovelace" {
			t.Errorf("name %q", n)
		}
		if e := strings.TrimSpace(git(t, dir, "config", "--local", "user.email")); e != "ada@example.com" {
			t.Errorf("email %q", e)
		}
		expectCode(t, b.SetIdentity(dir, "Bad <name>", "a@b", shared.ScopeLocal), shared.CodeInvalidArgument)
		expectCode(t, b.SetIdentity(dir, "Name", "", shared.ScopeLocal), shared.CodeInvalidArgument)
	})

	t.Run("keeps branches out of Clean up branches in the repository config, shared by its worktrees", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "config", "extensions.worktreeConfig", "true")
		linked := filepath.Join(tempDir(t), "linked")
		git(t, dir, "worktree", "add", "-q", "-b", "feat/x", linked)

		must(t, b.KeepBranch(dir, "pre", true))
		must(t, b.KeepBranch(linked, "env/*", true))
		must(t, b.KeepBranch(dir, "pre", true))
		must(t, b.KeepBranch(dir, "fix(1).a+b", true))
		all := []string{"pre", "env/*", "fix(1).a+b"}
		if got := strings.Split(strings.TrimSpace(git(t, dir, "config", "--local", "--get-all", "adar.keepBranch")), "\n"); !slices.Equal(got, all) {
			t.Errorf("config %q", got)
		}
		if got := kept(t, linked); !slices.Equal(got, all) {
			t.Errorf("from the worktree %q", got)
		}
		if exists(dir, ".git/worktrees/linked/config.worktree") {
			t.Error("written to the worktree's config")
		}
		// Removing matches the exact value only (not as a regular expression).
		must(t, b.KeepBranch(dir, "fix(1)xa+b", false))
		must(t, b.KeepBranch(dir, "fix(1).a+b", false))
		must(t, b.KeepBranch(linked, "pre", false))
		if got := kept(t, dir); !slices.Equal(got, []string{"env/*"}) {
			t.Errorf("after removing %q", got)
		}
		must(t, b.KeepBranch(dir, "env/*", false))
		if got := kept(t, dir); len(got) != 0 {
			t.Errorf("all removed %q", got)
		}
		for _, bad := range []string{"-pre", "a b", "a..b", ""} {
			expectCode(t, b.KeepBranch(dir, bad, true), shared.CodeInvalidArgument)
		}
	})

	t.Run("reads only valid kept names", func(t *testing.T) {
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		for _, v := range []string{"qa", "--force", "qa", "release/*"} {
			git(t, dir, "config", "--add", "adar.keepBranch", v)
		}
		if got := kept(t, dir); !slices.Equal(got, []string{"qa", "release/*"}) {
			t.Errorf("kept %q", got)
		}
	})

	t.Run("sets the global identity in the (isolated) global config", func(t *testing.T) {
		must(t, b.SetIdentity("", "Global Name", "global@example.com", shared.ScopeGlobal))
		if !strings.Contains(read(t, filepath.Dir(cfg), filepath.Base(cfg)), "Global Name") {
			t.Error("not in the global config")
		}
	})

	t.Run("sets the global identity of the git that runs a repository", func(t *testing.T) {
		dir := initRepo(t)
		must(t, b.SetIdentity(dir, "Repo Global", "repo-global@example.com", shared.ScopeGlobal))
		if !strings.Contains(read(t, filepath.Dir(cfg), filepath.Base(cfg)), "repo-global@example.com") {
			t.Error("not in the global config")
		}
		if out, _ := gitMayFail(dir, []string{"config", "--local", "--list"}, gitOpts{}); strings.Contains(out, "repo-global@example.com") {
			t.Error("written locally")
		}
		expectCode(t, b.SetIdentity(dir, "Name", "a@b", shared.ScopeSystem), shared.CodeInvalidArgument)
	})

	t.Run("updates submodules", func(t *testing.T) {
		sub := initRepo(t)
		commitFile(t, sub, "s.txt", "s\n", "sub")
		dir := initRepo(t)
		commitFile(t, dir, "a.txt", "a\n", "a")
		git(t, dir, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "libs/sub")
		git(t, dir, "commit", "-q", "-m", "add sub")
		parent := tempDir(t)
		git(t, parent, "clone", "-q", dir, "clone")
		cloned := filepath.Join(parent, "clone")
		// Local-path submodule clones need this since git 2.38.1 (goes to the isolated global config).
		git(t, cloned, "config", "--global", "protocol.file.allow", "always")
		must(t, b.UpdateSubmodules(cloned, shared.SubmoduleOptions{Init: true, Recursive: true}))
		if read(t, cloned, "libs/sub/s.txt") != "s\n" {
			t.Error("submodule not updated")
		}
	})
}
