package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRemotesDialog(t *testing.T) {
	t.Run("lists the remotes, adds one and fetches it, and renames one", func(t *testing.T) {
		parent := realTempDir(t)
		mustGit := func(dir string, args ...string) {
			t.Helper()
			if out, err := runTestGit(dir, args...); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		mustGit(parent, "init", "-q", "--bare", "-b", "main", "origin.git")
		mustGit(parent, "init", "-q", "--bare", "-b", "main", "fork.git")
		mustGit(parent, "clone", "-q", "origin.git", "work")
		work := filepath.Join(parent, "work")
		if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mustGit(work, "add", "a.txt")
		mustGit(work, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "first")
		mustGit(work, "push", "-q", "-u", "origin", "main")
		mustGit(work, "remote", "set-url", "--push", "origin", "git@github.com:me/work.git")
		mustGit(filepath.Join(parent, "origin.git"), "push", "-q", filepath.Join(parent, "fork.git"), "main")

		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(work) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(work) + `],"activeTab":` + quoted(work) + `,"autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		for range 5 {
			tt.Frame()
		}
		a.ManageRemotes(work)
		tt.Frame()
		if !tt.HasExactText("origin") || !tt.HasExactText(filepath.ToSlash(filepath.Join(parent, "origin.git"))) || !tt.HasExactText("git@github.com:me/work.git") || !tt.HasExactText("push") {
			t.Errorf("texts %q", tt.Texts())
		}
		if err := tt.Click("Add remote"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasExactText("HTTPS and SSH URLs work for public and private repositories.") {
			t.Fatalf("no form: %q", tt.Texts())
		}
		// origin is there, so the name offered is upstream.
		tt.Type(filepath.Join(parent, "fork.git"))
		tt.Frame()
		shot(t, tt, "add-remote")
		if err := tt.Click("Add remote"); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			tt.Frame()
		}
		if out, _ := runTestGit(work, "remote"); strings.Join(strings.Fields(out), " ") != "origin upstream" {
			t.Errorf("remotes %q", out)
		}
		if out, _ := runTestGit(work, "branch", "-r", "--format=%(refname:short)"); !strings.Contains(out, "upstream/main") {
			t.Errorf("upstream not fetched: %q", out)
		}
		shot(t, tt, "remotes")
		if a.remotesFor.Peek() != work || !tt.HasExactText("upstream") {
			t.Errorf("the list does not show upstream: %q", tt.Texts())
		}
		if err := tt.Click("Rename upstream"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type("origin")
		tt.Frame()
		if !tt.HasText("A remote with this name already exists") {
			t.Errorf("no problem: %q", tt.Texts())
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type("fork")
		if err := tt.Click("Rename"); err != nil {
			t.Fatal(err)
		}
		for range 5 {
			tt.Frame()
		}
		if out, _ := runTestGit(work, "remote"); strings.Join(strings.Fields(out), " ") != "fork origin" {
			t.Errorf("remotes %q", out)
		}
	})
}
