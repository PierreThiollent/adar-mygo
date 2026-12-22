package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDropBranchOnAnother(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := runTestGit(repo, append([]string{"-c", "user.name=A", "-c", "user.email=a@x"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	git("checkout", "-q", "-b", "feature")
	git("commit", "-q", "--allow-empty", "-m", "on feature")
	git("checkout", "-q", "main")
	a.refresh(repo)
	tt.Frame()

	// The branches are looked for in the left panel: the toolbar names the one checked out too.
	center := func(label string) ui.Point {
		t.Helper()
		for _, e := range tt.AccessAll() {
			if e.Name == label && e.Bounds.X < 200 && e.Bounds.Y > 100 {
				return e.Bounds.Center()
			}
		}
		t.Fatalf("no %q in the left panel", label)
		return ui.Point{}
	}
	tt.Drag(center("feature"), center("main"))
	tt.Frame()
	m := a.refDrop.Peek()
	if m == nil {
		t.Fatal("no menu where the branch was dropped")
	}
	eq(t, "title", m.title, "feature → main")
	if !tt.HasText("Merge feature into main") {
		t.Errorf("menu %q", tt.Texts())
	}
	shot(t, tt, "ref-drop")
	if err := tt.Click("Fast-forward main to feature"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	eq(t, "main", git("rev-parse", "main"), git("rev-parse", "feature"))
	if a.refDrop.Peek() != nil {
		t.Error("the menu stays once an action was chosen")
	}
}

func TestMergeIntoAnotherBranch(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	if _, err := runTestGit(repo, "branch", "other"); err != nil {
		t.Fatal(err)
	}
	a.refresh(repo)
	tt.Frame()
	a.mergeInto(repo, "main", "other")
	q := a.question.Peek()
	if q == nil {
		t.Fatal("checks out another branch without asking")
	}
	q.onConfirm("")
	eq(t, "checked out", a.currentBranch(repo), "other")
}

func TestStashSomeFiles(t *testing.T) {
	a, tt, repo, _, _ := newNoticeApp(t)
	for _, name := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.refresh(repo)
	tt.Frame()
	a.stash(repo, "", "one.txt")
	left := a.status.Peek()[repo].Unstaged
	if len(left) != 1 || left[0].Path != "two.txt" {
		t.Errorf("left %+v", left)
	}
	eq(t, "stashes", len(a.refs.Peek()[repo].Stashes), 1)
}
