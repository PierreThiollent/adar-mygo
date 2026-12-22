package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorktreesInTheWindow(t *testing.T) {
	t.Run("makes a worktree for a new branch, lists it in the left panel, and removes it", func(t *testing.T) {
		parent := realTempDir(t)
		repo := filepath.Join(parent, "app")
		if err := os.Mkdir(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "first"}} {
			if _, err := runTestGit(repo, args...); err != nil {
				t.Fatal(err)
			}
		}
		a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		a.NewWorktree(repo, "")
		tt.Frame()
		for _, text := range []string{"New worktree", "Existing branch", "New branch", "Create worktree"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		// Every branch is checked out: the dialog starts on a new branch.
		tt.Type("feature/cards")
		tt.Frame()
		// The folder proposed is next to the repository, named after it and the branch.
		want := filepath.Join(parent, "app-cards")
		if err := tt.Click("Open it in a new tab, in the same tab group"); err != nil {
			t.Fatal(err)
		}
		shot(t, tt, "worktree-new")
		if err := tt.Click("Create worktree"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		if _, err := os.Stat(want); err != nil {
			t.Fatalf("no worktree folder: %v", err)
		}
		shot(t, tt, "worktree-list")
		for _, text := range []string{"Worktrees", "app-cards", "feature/cards"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		wt, ok := a.worktreeOf(repo, want)
		if !ok {
			t.Fatalf("not listed: %+v", a.worktreeLists.Peek()[repo])
		}
		a.removeWorktree(repo, wt)
		tt.Frame()
		if err := tt.Click("Remove"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		if _, err := os.Stat(want); !os.IsNotExist(err) {
			t.Errorf("the folder is still there: %v", err)
		}
	})
}
