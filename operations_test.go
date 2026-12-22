package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// conflictRepo is a repository whose branch feature changes the line main changed too.
func conflictRepo(t *testing.T) string {
	t.Helper()
	dir := realTempDir(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := runTestGit(dir, append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com"}, args...)...); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("one\ntwo\nthree\n")
	git("add", "f.txt")
	git("commit", "-q", "-m", "first")
	git("checkout", "-q", "-b", "feature")
	write("one\nTWO from feature\nthree\n")
	git("commit", "-q", "-am", "feature changes two")
	git("checkout", "-q", "main")
	write("one\ntwo on main\nthree\n")
	git("commit", "-q", "-am", "main changes two")
	return dir
}

func frames(tt *ui.Tester, n int) {
	for range n {
		tt.Frame()
	}
}

func TestOperationsInTheWindow(t *testing.T) {
	t.Run("merges into a conflict, resolves it in the conflict tool and commits the merge from the banner", func(t *testing.T) {
		repo := conflictRepo(t)
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `,"autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 5)
		a.Merge(repo, "feature")
		frames(tt, 6)
		shot(t, tt, "merge-banner")
		if !tt.HasExactText("Merge in progress") || !tt.HasExactText("1 conflicted file") {
			t.Fatalf("banner: %q", tt.Texts())
		}
		if err := tt.Click("Resolve"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 6)
		shot(t, tt, "conflict-tool")
		for _, want := range []string{"f.txt", "Both modified", "Conflict 1 of 1", "0 of 1 resolved", "main", "feature"} {
			if !tt.HasExactText(want) {
				t.Errorf("no %q in %q", want, tt.Texts())
			}
		}
		if err := tt.Click("Take conflict 1 from B"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Take conflict 1 from A"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 2)
		shot(t, tt, "conflict-chosen")
		if !tt.HasExactText("1 of 1 resolved") {
			t.Errorf("progress: %q", tt.Texts())
		}
		if err := tt.Click("Save and mark resolved"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		data, _ := os.ReadFile(filepath.Join(repo, "f.txt"))
		if string(data) != "one\nTWO from feature\ntwo on main\nthree\n" {
			t.Errorf("resolved as %q", data)
		}
		if !tt.HasExactText("All conflicts resolved") || a.conflictOpen.Peek()[repo] != "" {
			t.Errorf("after save: %q", tt.Texts())
		}
		if err := tt.Click("Commit merge"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		if out, _ := runTestGit(repo, "log", "-1", "--format=%P"); len(strings.Fields(out)) != 2 {
			t.Errorf("not a merge commit: %q", out)
		}
		if tt.HasText("Merge in progress") {
			t.Error("the banner stays")
		}
	})

	t.Run("stashes, pops, and undoes a commit back into the composer", func(t *testing.T) {
		repo := conflictRepo(t)
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `,"autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 5)
		if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a.loadRefs(repo)
		frames(tt, 4)
		if err := tt.Click("Stash"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 6)
		if out, _ := runTestGit(repo, "stash", "list"); strings.TrimSpace(out) == "" {
			t.Fatal("nothing stashed")
		}
		if err := tt.Click("Pop"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 6)
		if out, _ := runTestGit(repo, "stash", "list"); strings.TrimSpace(out) != "" {
			t.Errorf("stash left: %q", out)
		}
		// A commit, then Undo: its changes are staged again and its message back in the composer.
		if err := a.b.StageAll(repo); err != nil {
			t.Fatal(err)
		}
		opts := shared.CommitOptions{Message: "Change f\n\nBecause."}
		sha, err := a.b.Commit(repo, opts)
		if err != nil {
			t.Fatal(err)
		}
		a.recordCommit(repo, sha, opts, "")
		frames(tt, 4)
		if err := tt.Click("Undo"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		if out, _ := runTestGit(repo, "log", "-1", "--format=%s"); strings.TrimSpace(out) != "main changes two" {
			t.Errorf("HEAD at %q", out)
		}
		if d := a.drafts.Peek()[repo]; d.summary != "Change f" || d.description != "Because." {
			t.Errorf("draft %+v", d)
		}
	})
}

func TestInteractiveRebaseInTheWindow(t *testing.T) {
	t.Run("squashes, rewords and runs the rebase, then Undo puts the history back", func(t *testing.T) {
		repo := realTempDir(t)
		git := func(args ...string) string {
			t.Helper()
			out, err := runTestGit(repo, append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com"}, args...)...)
			if err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
			return out
		}
		git("init", "-q", "-b", "main")
		for _, n := range []string{"base", "one", "two", "three"} {
			if err := os.WriteFile(filepath.Join(repo, n+".txt"), []byte(n+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git("add", n+".txt")
			git("commit", "-q", "-m", "Add "+n)
		}
		base := strings.TrimSpace(git("rev-parse", "HEAD~3"))
		a, _ := newTestApp(t, map[string]string{
			"trusted.json":  `{"version":1,"repos":[` + quoted(repo) + `]}`,
			"settings.json": `{"openTabs":[` + quoted(repo) + `],"activeTab":` + quoted(repo) + `,"autoFetchMinutes":0}`,
		})
		tt := ui.NewTester(a.view, 1440, 900)
		frames(tt, 5)
		a.StartInteractiveRebase(repo, base)
		frames(tt, 6)
		shot(t, tt, "rebase-editor")
		if !tt.HasExactText("Interactive Rebase:") || !tt.HasExactText("3 commits: 3 pick") {
			t.Fatalf("editor: %q", tt.Texts())
		}
		// Squash "Add two" into "Add one", reword "Add three".
		choose := func(rev, item string) {
			t.Helper()
			if err := tt.Click("Action of " + short(strings.TrimSpace(git("rev-parse", rev)))); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if err := tt.ChooseMenuItem(item); err != nil {
				t.Fatal(err)
			}
		}
		choose("HEAD~1", "Squash — Meld into the previous commit, combining messages")
		frames(tt, 2)
		choose("HEAD", "Reword — Keep the commit, edit its message")
		frames(tt, 2)
		if err := tt.Focus("Edit new commit message"); err != nil {
			t.Fatal(err)
		}
		tt.KeyPress(ui.Cmd, ui.KeyA)
		tt.Type("Add three, reworded")
		frames(tt, 2)
		shot(t, tt, "rebase-planned")
		if !tt.HasExactText("3 commits: 1 pick, 1 reword, 1 squash") {
			t.Errorf("summary: %q", tt.Texts())
		}
		if err := tt.Click("Start Rebase"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		if got := git("log", "--format=%s", "-3"); got != "Add three, reworded\nAdd one\nAdd base\n" {
			t.Errorf("log %q", got)
		}
		if err := tt.Click("Undo"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		if got := git("log", "--format=%s", "-1"); got != "Add three\n" {
			t.Errorf("after undo %q", got)
		}

		// Drag the newest commit below the oldest one, once the toast of the undo is gone.
		tt.Advance(30 * time.Second)
		a.StartInteractiveRebase(repo, base)
		frames(tt, 6)
		handle := func(rev string) ui.Rect {
			t.Helper()
			b, ok := tt.Find("Action of " + short(strings.TrimSpace(git("rev-parse", rev))))
			if !ok {
				t.Fatalf("no row for %s", rev)
			}
			return b
		}
		from, to := handle("HEAD"), handle("HEAD~2")
		tt.Drag(ui.Point{X: from.X + 300, Y: from.Center().Y}, ui.Point{X: to.X + 300, Y: to.Y + to.H})
		frames(tt, 2)
		if err := tt.Click("Start Rebase"); err != nil {
			t.Fatal(err)
		}
		frames(tt, 8)
		if got := git("log", "--format=%s", "-3"); got != "Add two\nAdd one\nAdd three\n" {
			t.Errorf("after the drag %q", got)
		}
	})
}
