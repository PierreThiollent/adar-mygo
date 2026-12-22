package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTheLanesOfAWideGraph(t *testing.T) {
	t.Run("keeps the lanes in their column, says how many are hidden, and widens it on a click", func(t *testing.T) {
		repo := realTempDir(t)
		if _, err := runTestGit(repo, "init", "-q", "-b", "main"); err != nil {
			t.Fatal(err)
		}
		if _, err := runTestGit(repo, "-c", "user.name=A", "-c", "user.email=a@x", "commit", "-q", "--allow-empty", "-m", "base"); err != nil {
			t.Fatal(err)
		}
		// Forty commits on the base, each on a branch of its own: as many lanes, as an agent's snapshots make.
		for i := range 40 {
			sha, err := runTestGit(repo, "-c", "user.name=Waku", "-c", "user.email=waku@localhost", "commit-tree", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "-p", "main", "-m", fmt.Sprintf("Waku snapshot %d", i))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runTestGit(repo, "update-ref", fmt.Sprintf("refs/heads/snap-%02d", i), strings.TrimSpace(sha)); err != nil {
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
		tt.Frame()
		shot(t, tt, "lanes")
		badge := ""
		for _, text := range tt.Texts() {
			if strings.HasPrefix(text, "+") && len(text) > 1 && strings.Trim(text[1:], "0123456789") == "" {
				badge = text
			}
		}
		if badge == "" {
			t.Fatalf("no +N badge among %q", tt.Texts())
		}
		before := a.columns.Peek().Graph
		if err := tt.Click(badge[1:] + " lanes hidden — drag to widen, or click to fit"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if w := a.columns.Peek().Graph; w == nil || (before != nil && *w <= *before) {
			t.Errorf("graph width %v after fitting (was %v)", w, before)
		}
		shot(t, tt, "lanes-fit")
	})
}
