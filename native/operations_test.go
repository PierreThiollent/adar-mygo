package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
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
			"trusted.json":  `{"version":1,"repos":["` + repo + `"]}`,
			"settings.json": `{"openTabs":["` + repo + `"],"activeTab":"` + repo + `","autoFetchMinutes":0}`,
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
			"trusted.json":  `{"version":1,"repos":["` + repo + `"]}`,
			"settings.json": `{"openTabs":["` + repo + `"],"activeTab":"` + repo + `","autoFetchMinutes":0}`,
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
