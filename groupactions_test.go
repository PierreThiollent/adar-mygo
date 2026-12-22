package main

import (
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// newGroupApp is an app with three tabs, the first two in a group.
func newGroupApp(t *testing.T) *app {
	t.Helper()
	a, _ := newTestApp(t, nil)
	for _, p := range []string{rooted("/w/api"), rooted("/w/app"), rooted("/x/site")} {
		a.tabs.Set(append(slices.Clone(a.tabs.Peek()), openTab{Path: p, Info: shared.RepoInfo{Path: p, Name: folderName(p)}}))
	}
	a.saveGroups([]*shared.TabGroup{{ID: "g", Name: "Work", Color: "fern", Repos: []string{rooted("/w/api"), rooted("/w/app"), rooted("/w/docs")}}})
	return a
}

func tabPaths(a *app) []string {
	var paths []string
	for _, t := range a.tabs.Peek() {
		paths = append(paths, t.Path)
	}
	return paths
}

func TestGroupMenu(t *testing.T) {
	a := newGroupApp(t)
	t.Run("offers what applies to the group as it is", func(t *testing.T) {
		items := a.groupMenu("g")
		eq(t, "labels", menuLabels(items), []string{"Rename Group…", "Colour", "Collapse", "Open the Group’s Terminal", "Move Group Left", "Move Group Right", "Open All Repositories", "Fetch All (2 repositories)", "Ungroup", "Close Group"})
		left, _ := findMenuItem(items, "Move Group Left")
		right, _ := findMenuItem(items, "Move Group Right")
		eq(t, "moves left, right disabled", []bool{left.Disabled, right.Disabled}, []bool{true, false})
	})
	t.Run("moves the group past its neighbour", func(t *testing.T) {
		a.moveGroup("g", 1)
		eq(t, "tabs", tabPaths(a), []string{rooted("/x/site"), rooted("/w/api"), rooted("/w/app")})
	})
	t.Run("gives it a custom colour, remembered", func(t *testing.T) {
		a.setGroupColor("g", "#e8559a")
		g, _ := a.groupByID("g")
		eq(t, "colour", g.Color, shared.GroupColor("#e8559a"))
		eq(t, "recent", a.settings.Peek().RecentGroupColors, []shared.CustomGroupColor{"#e8559a"})
	})
	t.Run("closes its tabs and keeps it", func(t *testing.T) {
		a.closeGroup("g")
		eq(t, "tabs", tabPaths(a), []string{rooted("/x/site")})
		if _, ok := a.groupByID("g"); !ok {
			t.Error("the group went with its tabs")
		}
	})
	t.Run("shows on the welcome screen until it is forgotten", func(t *testing.T) {
		a.active.Set("")
		tt := ui.NewTester(a.view, 1440, 900)
		shot(t, tt, "welcome-groups")
		if !tt.HasText("Work") || !tt.HasText("3 repositories") {
			t.Fatalf("no group in %q", tt.Texts())
		}
		a.forgetGroup("g")
		tt.Frame()
		if tt.HasText("3 repositories") {
			t.Error("a forgotten group still shows")
		}
	})
}

func TestGroupColorDialog(t *testing.T) {
	a := newGroupApp(t)
	tt := ui.NewTester(a.view, 1440, 900)
	g, _ := a.groupByID("g")
	a.groupColorFor.Set(&g)
	shot(t, tt, "group-colour")
	tt.Frame()
	if err := tt.Click("Use colour"); err != nil {
		t.Fatal(err)
	}
	g, _ = a.groupByID("g")
	eq(t, "colour", g.Color, shared.GroupColor("#e8559a"))
}
