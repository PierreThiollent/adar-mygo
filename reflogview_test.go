package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTheReflogView(t *testing.T) {
	t.Run("groups the commits a reset left behind, lists every move, and makes a branch for a lost commit", func(t *testing.T) {
		repo := realTempDir(t)
		git := func(args ...string) {
			t.Helper()
			if _, err := runTestGit(repo, append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@x"}, args...)...); err != nil {
				t.Fatal(err)
			}
		}
		git("init", "-q", "-b", "main")
		git("commit", "-q", "--allow-empty", "-m", "Start")
		git("commit", "-q", "--allow-empty", "-m", "Try an idea")
		git("commit", "-q", "--allow-empty", "-m", "Polish the idea")
		git("reset", "-q", "--hard", "HEAD~2")
		a, p := newTestApp(t, map[string]string{"trusted.json": `{"version":1,"repos":[` + quoted(repo) + `]}`})
		p.picked = repo
		tt := ui.NewTester(a.view, 1440, 900)
		if err := tt.Click("Open a repository"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		a.RecoverLostCommits(repo)
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "reflog-lost")
		for _, text := range []string{"Reflog", "Lost commits", "Reset", "Polish the idea", "Try an idea", "Move main back"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		if err := tt.Click("Polish the idea"); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			tt.Frame()
		}
		shot(t, tt, "reflog-chosen")
		if !tt.HasText("Create branch here…") {
			t.Errorf("no note on the lost commit in %q", tt.Texts())
		}
		if err := tt.Click("Every move"); err != nil {
			t.Fatal(err)
		}
		for range 4 {
			tt.Frame()
		}
		shot(t, tt, "reflog-moves")
		for _, text := range []string{"WHAT HAPPENED", "reset", "commit"} {
			if !tt.HasText(text) {
				t.Errorf("no %q in %q", text, tt.Texts())
			}
		}
		tt.KeyPress(0, ui.KeyEscape)
		tt.Frame()
		if _, open := a.reflogOpen.Peek()[repo]; open {
			t.Error("the reflog stays open after Escape")
		}
	})
}
