package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGitConsoleDrawer(t *testing.T) {
	t.Run("opens with Ctrl+backquote, runs a git command in the repository and keeps it in the history", func(t *testing.T) {
		repo := realTempDir(t)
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
		tt.KeyPress(ui.Ctrl, ui.KeyBackquote)
		tt.Frame()
		if !a.consoleOpen.Peek() || !tt.HasText("Git console") {
			t.Fatalf("no console in %q", tt.Texts())
		}
		tt.Type("branch --show-current")
		tt.KeyPress(0, ui.KeyEnter)
		for range 3 {
			tt.Frame()
		}
		shot(t, tt, "console")
		for _, text := range []string{"git branch --show-current", "main", "exit 0"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if h := loadHistory(a.store, consoleHistoryKey, consoleHistoryMax); len(h) != 1 || h[0] != "branch --show-current" {
			t.Errorf("history %q", h)
		}
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if a.consoleOpen.Peek() {
			t.Error("the console stays open after Escape")
		}
	})
}
