package main

import (
	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOpeningGroups(t *testing.T) {
	root := realTempDir(t)
	repo := func(name string) string {
		r := filepath.Join(root, name)
		if err := os.MkdirAll(r, 0755); err != nil {
			t.Fatal(err)
		}
		actionGit(t, r, "init", "-b", "main")
		return r
	}
	check := func(t *testing.T, a *app, g shared.TabGroup, paths ...string) {
		t.Helper()
		var got []string
		for _, tab := range a.tabs.Peek() {
			got = append(got, tab.Path)
		}
		groups := a.groupsPeek()
		if !slices.Equal(got, paths) || len(groups) != 1 || groups[0].ID != g.ID || groups[0].Name != g.Name || groups[0].Color != g.Color || groups[0].Collapsed || !slices.Equal(groups[0].Repos, g.Repos) || a.question.Peek() != nil {
			t.Fatalf("tabs %v groups %+v question %+v", got, a.settings.Peek().TabGroups, a.question.Peek())
		}
	}
	api, appPath := repo("p/api"), repo("p/app")
	t.Run("keeps the group intact when another tab is clicked while a repository is loading", func(t *testing.T) {
		landing, x := repo("landing"), repo("x")
		a, _ := newTestApp(t, nil)
		a.openRepo(api)
		a.openRepo(x)
		a.active.Set(api)
		g := shared.TabGroup{ID: "g", Name: "Proj", Color: "sea", Repos: []string{api, appPath, landing}}
		a.saveGroups([]*shared.TabGroup{&g})
		run := a.run
		clicked := false
		a.run = func(work, done func()) {
			run(work, func() {
				if !clicked && a.active.Peek() == appPath {
					clicked = true
					a.active.Set(x)
				}
				done()
			})
		}
		a.openGroup("g")
		if !clicked || a.active.Peek() != api {
			t.Fatal("missing tab switch")
		}
		check(t, a, g, api, appPath, landing, x)
	})
	t.Run("reports members that are gone, or that git now resolves to an enclosing repository", func(t *testing.T) {
		pkg := filepath.Join(repo("mono"), "pkg")
		if err := os.Mkdir(pkg, 0755); err != nil {
			t.Fatal(err)
		}
		gone, ok := filepath.Join(root, "gone"), repo("ok")
		a, _ := newTestApp(t, nil)
		g := shared.TabGroup{ID: "g", Name: "Libs", Color: "ember", Repos: []string{pkg, gone, ok}, Collapsed: true}
		a.saveGroups([]*shared.TabGroup{&g})
		a.openGroup("g")
		g.Repos = []string{ok, pkg, gone}
		check(t, a, g, ok)
	})
	t.Run("reopens the saved group of that folder when it is reached through another path", func(t *testing.T) {
		alias := filepath.Join(root, "alias")
		if err := os.Symlink(filepath.Dir(api), alias); err != nil {
			t.Skip(err)
		}
		a, _ := newTestApp(t, nil)
		g := shared.TabGroup{ID: "saved", Name: "Proj (work)", Color: "heather", Repos: []string{api, appPath}}
		a.saveGroups([]*shared.TabGroup{&g})
		a.openRepo(alias)
		check(t, a, g, api, appPath)
	})
	t.Run("asks before creating a group for a new folder", func(t *testing.T) {
		a, _ := newTestApp(t, nil)
		a.openRepo(filepath.Dir(api))
		q := a.question.Peek()
		if q == nil || len(q.choices) != 2 || len(a.tabs.Peek()) != 0 {
			t.Fatal(q)
		}
		answerAction(t, a, "Continue", q.choices[0])
		groups := a.groupsPeek()
		if len(groups) != 1 || groups[0].Name != "p" || !slices.Equal(groups[0].Repos, []string{api, appPath}) {
			t.Fatal(groups)
		}
	})
}
