package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

func failed(stderr, stdout string, code int) Result {
	return Result{Stderr: stderr, Stdout: stdout, Code: code}
}

func lines(l ...string) string { return strings.Join(l, "\n") }

func message(t *testing.T, e *shared.AdarError) string {
	t.Helper()
	if e == nil {
		t.Fatal("no error")
	}
	return e.Message
}

func TestGitError(t *testing.T) {
	t.Run("lists the files blocking a checkout and keeps the raw stderr", func(t *testing.T) {
		stderr := lines(
			"error: Your local changes to the following files would be overwritten by checkout:",
			"\tconflict.txt",
			"\tsrc/values.ts",
			"Please commit your changes or stash them before you switch branches.",
			"Aborting",
		)
		e := GitError("git checkout x", failed(stderr, "", 1))
		if message(t, e) != "Your local changes to conflict.txt, src/values.ts would be overwritten by checkout. Commit, stash or discard them first." || e.Code != shared.CodeDirtyWorktree || e.Stderr != stderr {
			t.Errorf("got %+v", e)
		}
	})

	t.Run("summarises long file lists and untracked files", func(t *testing.T) {
		many := lines("error: Your local changes to the following files would be overwritten by merge:", "\ta", "\tb", "\tc", "\td", "\te", "Aborting")
		if got := message(t, GitError("git merge", failed(many, "", 1))); got != "Your local changes to a, b, c and 2 more would be overwritten by merge. Commit, stash or discard them first." {
			t.Errorf("many: %q", got)
		}
		untracked := lines("error: The following untracked working tree files would be overwritten by checkout:", "\tnew.txt", "Please move or remove them before you switch branches.")
		e := GitError("git checkout", failed(untracked, "", 1))
		if message(t, e) != "Untracked file new.txt would be overwritten by checkout. Move or remove it first." || e.Code != shared.CodeDirtyWorktree {
			t.Errorf("untracked: %+v", e)
		}
	})

	t.Run("explains authentication and network failures", func(t *testing.T) {
		if got := message(t, GitError("git fetch", failed("fatal: Authentication failed for 'https://github.com/me/private.git/'", "", 1))); got != "Authentication failed for github.com. Check your username and password or access token." {
			t.Errorf("auth: %q", got)
		}
		pk := GitError("git fetch", failed("git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.", "", 1))
		if !strings.HasPrefix(message(t, pk), "SSH authentication failed") || pk.Code != shared.CodeAuthFailed {
			t.Errorf("publickey: %+v", pk)
		}
		if got := message(t, GitError("git fetch", failed("fatal: could not read Username for 'https://gitlab.com': terminal prompts disabled", "", 1))); got != "Authentication required for gitlab.com: no credentials were provided." {
			t.Errorf("no credentials: %q", got)
		}
		dns := GitError("git fetch", failed("fatal: unable to access 'https://adar-qa.invalid/repo.git/': Could not resolve host: adar-qa.invalid", "", 1))
		if message(t, dns) != "Could not reach adar-qa.invalid. Check your network connection." || dns.Code != shared.CodeNetwork {
			t.Errorf("dns: %+v", dns)
		}
		if got := message(t, GitError("git fetch", failed("fatal: unable to access 'http://127.0.0.1:9/x.git/': Failed to connect to 127.0.0.1 port 9: Connection refused", "", 1))); got != "Could not connect to http://127.0.0.1:9/x.git. Check your network connection." {
			t.Errorf("refused: %q", got)
		}
	})

	t.Run(`explains rejected pushes while keeping the "rejected" text for the UI`, func(t *testing.T) {
		stderr := lines(
			"To /srv/origin.git",
			" ! [rejected]        main -> main (fetch first)",
			"error: failed to push some refs to '/srv/origin.git'",
			"hint: Updates were rejected because the remote contains work that you do not",
		)
		e := GitError("git push", failed(stderr, "", 1))
		if message(t, e) != "Push rejected: the remote branch has commits you do not have. Pull first, or force push." || e.Code != shared.CodeGitFailed || !strings.Contains(e.Stderr, "[rejected]") {
			t.Errorf("got %+v", e)
		}
		if got := message(t, GitError("git push", failed(" ! [remote rejected] main -> main (protected branch hook declined)\nerror: failed to push some refs to 'x'", "", 1))); got != "The remote rejected the push: protected branch hook declined." {
			t.Errorf("hook: %q", got)
		}
	})

	t.Run("explains stale locks, missing identity, signing and vanished upstreams", func(t *testing.T) {
		if got := message(t, GitError("git commit", failed("fatal: Unable to create '/r/.git/index.lock': File exists.\n\nAnother git process seems to be running", "", 1))); got != "Another Git process seems to be running in this repository (.git/index.lock exists). If none is running, delete that file and try again." {
			t.Errorf("lock: %q", got)
		}
		for stderr, prefix := range map[string]string{
			"Author identity unknown\n\n*** Please tell me who you are.\nfatal: unable to auto-detect email address":           "Git needs your name and email",
			"error: gpg failed to sign the data\nfatal: failed to write commit object":                                         "Signing the commit failed",
			"Your configuration specifies to merge with the ref 'refs/heads/x'\nfrom the remote, but no such ref was fetched.": "The upstream branch no longer exists",
		} {
			if got := message(t, GitError("git x", failed(stderr, "", 1))); !strings.HasPrefix(got, prefix) {
				t.Errorf("%q: %q, want it to start with %q", stderr, got, prefix)
			}
		}
	})

	t.Run("lists the files of merge-ort's one-line index check (stash apply --index)", func(t *testing.T) {
		stderr := lines("error: Your local changes to the following files would be overwritten by merge:", "  README.md new.txt old.txt", "Index was not unstashed.")
		e := GitError("git stash apply --index stash@{0}", failed(stderr, "On branch main\nChanges not staged for commit:\n\tmodified:   README.md\n", 1))
		if message(t, e) != "Your local changes to README.md, new.txt, old.txt would be overwritten by merge. Commit, stash or discard them first." || e.Code != shared.CodeDirtyWorktree || e.Stderr != stderr {
			t.Errorf("got %+v", e)
		}
		if regexp.MustCompile(`(?i):$|^error`).MatchString(e.Message) {
			t.Errorf("unclean message %q", e.Message)
		}
	})

	t.Run("handles dirty refusals without a file list, and removals of untracked files", func(t *testing.T) {
		pick := GitError("git cherry-pick x", failed("error: your local changes would be overwritten by cherry-pick.\nhint: commit your changes or stash them to proceed.\nfatal: cherry-pick failed", "", 1))
		if message(t, pick) != "Your local changes would be overwritten by cherry-pick. Commit, stash or discard them first." || pick.Code != shared.CodeDirtyWorktree {
			t.Errorf("cherry-pick: %+v", pick)
		}
		removed := GitError("git checkout x", failed("error: The following untracked working tree files would be removed by checkout:\n\ta.txt\n\tb.txt\nPlease move or remove them before you switch branches.\nAborting", "", 1))
		if got := message(t, removed); got != "Untracked files a.txt, b.txt would be removed by checkout. Move or remove them first." {
			t.Errorf("removed: %q", got)
		}
	})

	t.Run(`does not take file names containing "ssl" for a network error`, func(t *testing.T) {
		for stderr, want := range map[string]shared.AdarErrorCode{
			"error: Your local changes to the following files would be overwritten by checkout:\n\tsrc/ssl.ts\n\topenssl.cnf\nAborting": shared.CodeDirtyWorktree,
			"fatal: unable to access 'https://x/': SSL certificate problem: self-signed certificate":                                    shared.CodeNetwork,
			"fatal: gnutls_handshake() failed: Error in the pull function.":                                                             shared.CodeNetwork,
		} {
			if got := ClassifyGitError(stderr); got != want {
				t.Errorf("ClassifyGitError(%q) = %q, want %q", stderr, got, want)
			}
		}
	})

	t.Run("makes clean fallback messages: no prefix, no trailing colon, listed entries appended, no repeats", func(t *testing.T) {
		if got := message(t, GitError("git add x", failed("The following paths are ignored by one of your .gitignore files:\ndist\nhint: Use -f if you really want to add them.", "", 1))); got != "The following paths are ignored by one of your .gitignore files" {
			t.Errorf("ignored: %q", got)
		}
		if got, ok := SummarizeGitOutput("error: The following paths have problems:\n\ta b.txt\n\tc.txt\nfatal: done", false); !ok || got != "The following paths have problems: a b.txt, c.txt" {
			t.Errorf("summary: %q, %v", got, ok)
		}
		if got, ok := SummarizeGitOutput("hint: only a hint\n\n", false); ok {
			t.Errorf("only a hint: %q", got)
		}
		// Nothing on stderr: git's stdout explains (e.g. "nothing to commit").
		if got := message(t, GitError("git commit", failed("", "On branch main\nnothing to commit, working tree clean\n", 1))); got != "nothing to commit, working tree clean" {
			t.Errorf("stdout: %q", got)
		}
		if got := message(t, GitError("git x", failed("", "", 3))); got != "git exited with code 3" {
			t.Errorf("silent: %q", got)
		}
		if got := StripGitPrefix("error: fatal: boom"); got != "boom" {
			t.Errorf("StripGitPrefix = %q", got)
		}
		for in, want := range map[string]string{
			"Could not apply abc. Could not apply abc. error: could not apply abc.": "Could not apply abc.",
			"One.\nTwo. One": "One.\nTwo.",
		} {
			if got := DedupeSentences(in); got != want {
				t.Errorf("DedupeSentences(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("falls back to git's first error line", func(t *testing.T) {
		if got := message(t, GitError("git branch", failed("fatal: a branch named 'x' already exists", "", 1))); got != "a branch named 'x' already exists" {
			t.Errorf("got %q", got)
		}
		if got, ok := FriendlyMessage(shared.CodeGitFailed, "fatal: something else"); ok {
			t.Errorf("FriendlyMessage = %q", got)
		}
	})

	t.Run("classifies dirty worktrees before conflicts", func(t *testing.T) {
		if got := ClassifyGitError("error: Your local changes to the following files would be overwritten by checkout:\n\tconflict.txt"); got != shared.CodeDirtyWorktree {
			t.Errorf("dirty: %q", got)
		}
		if got := ClassifyGitError("CONFLICT (content): Merge conflict in a.txt"); got != shared.CodeConflict {
			t.Errorf("conflict: %q", got)
		}
	})
}

func TestCommandDisplay(t *testing.T) {
	t.Run("hides credentials embedded in URLs", func(t *testing.T) {
		if got := CommandDisplay([]string{"clone", "--", "https://me:ghp_secret@github.com/me/x.git", "/tmp/x"}); got != "git clone -- https://***@github.com/me/x.git /tmp/x" {
			t.Errorf("got %q", got)
		}
		if got := CommandDisplay([]string{"fetch", "origin"}); got != "git fetch origin" {
			t.Errorf("got %q", got)
		}
	})
}

func TestRunGit(t *testing.T) {
	t.Run("reports a missing working directory as NOT_FOUND (not GIT_NOT_INSTALLED)", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, cwd := range []string{filepath.Join(dir, "gone"), filepath.Join(dir, "file", "sub")} {
			for _, allow := range []bool{false, true} {
				_, err := RunGit(context.Background(), []string{"status"}, RunOptions{Dir: cwd, AllowFailure: allow})
				var e *shared.AdarError
				if !errors.As(err, &e) || e.Code != shared.CodeNotFound || !allow && e.Message != "Repository folder not found: "+cwd {
					t.Errorf("%s (allowFailure %v): %v", cwd, allow, err)
				}
			}
		}
	})
}
