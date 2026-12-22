package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

// The git parts of system/system.test.ts: git's version, the worktree signature and ignored paths.

func TestParseGitVersion(t *testing.T) {
	t.Run("parses git --version output", func(t *testing.T) {
		for in, want := range map[string]string{"git version 2.54.0 (Apple Git-157)\n": "2.54.0 (Apple Git-157)", "git version 2.43.0.windows.1": "2.43.0.windows.1", "": ""} {
			if got := ParseGitVersion(in); got != want {
				t.Errorf("%q: %q", in, got)
			}
		}
	})
}

func TestWatcherFallbackHelpers(t *testing.T) {
	t.Run("changes the worktree signature on every edit, also of already-modified files", func(t *testing.T) {
		repo := t.TempDir()
		t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
		t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(repo, "..", "no-global-config"))
		run := func(args ...string) {
			cmd := exec.Command("git", args...)
			cmd.Dir = repo
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		run("init", "-q", "-b", "main")
		os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("dist/\n"), 0o644)
		os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644)
		run("add", "-A")
		run("-c", "user.name=T", "-c", "user.email=t@e", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "init")
		sig := func() string {
			s, ok := WorktreeSignature(repo)
			if !ok {
				t.Fatal("no signature")
			}
			return s
		}
		s0 := sig()
		if !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(s0) || sig() != s0 {
			t.Errorf("s0 %q", s0)
		}
		os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o644)
		s1 := sig()
		os.WriteFile(filepath.Join(repo, "a.txt"), []byte("three, longer\n"), 0o644)
		s2 := sig()
		if s1 == s0 || s2 == s1 {
			t.Error("unchanged")
		}
		// Ignored files do not change it.
		os.Mkdir(filepath.Join(repo, "dist"), 0o755)
		os.WriteFile(filepath.Join(repo, "dist", "out.js"), []byte("x"), 0o644)
		if sig() != s2 {
			t.Error("an ignored file changed it")
		}
		ignored := IgnoredPaths(repo, []string{"dist/out.js", "a.txt", "dist"})
		if len(ignored) != 2 || !ignored["dist"] || !ignored["dist/out.js"] {
			t.Errorf("ignored %v", ignored)
		}
		if _, ok := WorktreeSignature(filepath.Join(repo, "missing")); ok {
			t.Error("a missing folder has a signature")
		}
	})
}
