package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// testGroup creates an expanded group.
func testGroup(id string, repos ...string) *shared.TabGroup {
	return &shared.TabGroup{ID: id, Name: id, Color: "sea", Repos: repos}
}

// sameTabs checks slice identity for a nonempty strip.
func sameTabs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) || &got[0] != &want[0] {
		t.Error("tab slice replaced")
	}
}

// groupRepos extracts the membership lists.
func groupRepos(groups []*shared.TabGroup) [][]string {
	var repos [][]string
	for _, g := range groups {
		repos = append(repos, g.Repos)
	}
	return repos
}

// TestArrangeTabs covers arrangeTabs.
func TestArrangeTabs(t *testing.T) {
	t.Run("pulls each group together at its first tab, keeping everything else in place", func(t *testing.T) {
		groups := []*shared.TabGroup{testGroup("p", "/p/api", "/p/app")}
		checkModel(t, arrangeTabs([]string{"/x", "/p/api", "/y", "/p/app", "/z"}, groups), []string{"/x", "/p/api", "/p/app", "/y", "/z"})
		checkModel(t, arrangeTabs([]string{"/p/app", "/x", "/p/api"}, groups), []string{"/p/app", "/p/api", "/x"})
	})
	t.Run("returns the same array when nothing moves", func(t *testing.T) {
		tabs := []string{"/a", "/b"}
		sameTabs(t, arrangeTabs(tabs, []*shared.TabGroup{testGroup("g", "/a", "/b")}), tabs)
		sameTabs(t, arrangeTabs(tabs, nil), tabs)
	})
}

// TestSyncGroupOrder covers syncGroupOrder.
func TestSyncGroupOrder(t *testing.T) {
	t.Run("orders open members like the tabs and keeps closed ones after them", func(t *testing.T) {
		g := testGroup("p", "/p/api", "/p/landing", "/p/app")
		out := syncGroupOrder([]*shared.TabGroup{g}, []string{"/p/app", "/p/api"})
		if len(out) == 0 || out[0] == nil {
			t.Error("missing p")
		} else {
			checkModel(t, out[0].Repos, []string{"/p/app", "/p/api", "/p/landing"})
		}
		same := testGroup("q", "/a", "/b")
		if got := syncGroupOrder([]*shared.TabGroup{same}, []string{"/a", "/b"}); len(got) == 0 || got[0] != same {
			t.Error("unchanged group replaced")
		}
	})
}

// TestTabSegments covers tabSegments.
func TestTabSegments(t *testing.T) {
	t.Run("splits arranged tabs into ungrouped tabs and group runs with their indices", func(t *testing.T) {
		groups := []*shared.TabGroup{testGroup("p", "/p/api", "/p/app")}
		var got []string
		for _, s := range tabSegments([]string{"/x", "/p/api", "/p/app", "/y"}, groups) {
			if s.group == nil {
				got = append(got, s.tab.path)
				continue
			}
			var indices []string
			for _, tab := range s.tabs {
				indices = append(indices, strconv.Itoa(tab.index))
			}
			got = append(got, s.group.ID+":"+strings.Join(indices, ","))
		}
		checkModel(t, got, []string{"/x", "p:1,2", "/y"})
	})
}

// TestDropPlacement covers dropPlacement.
func TestDropPlacement(t *testing.T) {
	t.Run("joins a group when dropped inside it", func(t *testing.T) {
		tabs := []string{"/x", "/p/api", "/p/app", "/p/landing", "/y"}
		g := testGroup("p", "/p/api", "/p/app", "/p/landing")

		groups := []*shared.TabGroup{g}
		checkModel(t, dropPlacement(tabs, groups, 0, 2, false, ""), tabPlacement{to: 1, groupID: "p"})
		checkModel(t, dropPlacement(tabs, groups, 4, 2, true, ""), tabPlacement{to: 3, groupID: "p"})
	})
	t.Run("lands outside when dropped on a group edge", func(t *testing.T) {
		tabs := []string{"/x", "/p/api", "/p/app", "/p/landing", "/y"}
		g := testGroup("p", "/p/api", "/p/app", "/p/landing")

		groups := []*shared.TabGroup{g}
		checkModel(t, dropPlacement(tabs, groups, 0, 1, false, ""), tabPlacement{to: 0, groupID: ""})
		checkModel(t, dropPlacement(tabs, groups, 0, 3, true, ""), tabPlacement{to: 3, groupID: ""})
		checkModel(t, dropPlacement(tabs, groups, 4, 1, false, ""), tabPlacement{to: 1, groupID: ""})
	})
	t.Run("only reorders a member dropped on its own group edge", func(t *testing.T) {
		tabs := []string{"/x", "/p/api", "/p/app", "/p/landing", "/y"}
		g := testGroup("p", "/p/api", "/p/app", "/p/landing")

		groups := []*shared.TabGroup{g}
		checkModel(t, dropPlacement(tabs, groups, 3, 1, false, ""), tabPlacement{to: 1, groupID: "p"})
	})
	t.Run("treats the shown tab of a collapsed group as its edges, landing outside the whole group", func(t *testing.T) {
		tabs := []string{"/x", "/p/api", "/p/app", "/p/landing", "/y"}
		g := testGroup("p", "/p/api", "/p/app", "/p/landing")
		g.Collapsed = true
		groups := []*shared.TabGroup{g}
		checkModel(t, dropPlacement(tabs, groups, 4, 2, true, "/p/app"), tabPlacement{to: 4, groupID: ""})
		checkModel(t, dropPlacement(tabs, groups, 0, 2, false, "/p/app"), tabPlacement{to: 0, groupID: ""})
		checkModel(t, dropPlacement(tabs, groups, 0, 3, false, "/p/landing"), tabPlacement{to: 0, groupID: ""})
	})
	t.Run("leaves the group when dropped next to an ungrouped tab", func(t *testing.T) {
		tabs := []string{"/x", "/p/api", "/p/app", "/p/landing", "/y"}
		g := testGroup("p", "/p/api", "/p/app", "/p/landing")

		groups := []*shared.TabGroup{g}
		checkModel(t, dropPlacement(tabs, groups, 2, 4, true, ""), tabPlacement{to: 4, groupID: ""})
		checkModel(t, dropPlacement(tabs, groups, 2, 0, false, ""), tabPlacement{to: 0, groupID: ""})
	})
}

// TestMoveGroupTabs covers moveGroupTabs.
func TestMoveGroupTabs(t *testing.T) {
	t.Run("moves a whole group past ungrouped tabs and other groups, never inside one", func(t *testing.T) {
		tabs := []string{"/a/1", "/a/2", "/x", "/b/1", "/y", "/c/1", "/c/2"}
		groups := []*shared.TabGroup{testGroup("a", "/a/1", "/a/2"), testGroup("b", "/b/1"), testGroup("c", "/c/1", "/c/2")}
		checkModel(t, moveGroupTabs(tabs, groups, "a", 4, true), []string{"/x", "/b/1", "/y", "/a/1", "/a/2", "/c/1", "/c/2"})
		checkModel(t, moveGroupTabs(tabs, groups, "a", 6, true), []string{"/x", "/b/1", "/y", "/c/1", "/c/2", "/a/1", "/a/2"})
		checkModel(t, moveGroupTabs(tabs, groups, "a", 6, false), []string{"/x", "/b/1", "/y", "/a/1", "/a/2", "/c/1", "/c/2"})
		checkModel(t, moveGroupTabs(tabs, groups, "c", 0, false), []string{"/c/1", "/c/2", "/a/1", "/a/2", "/x", "/b/1", "/y"})
		checkModel(t, moveGroupTabs(tabs, groups, "b", 2, false), []string{"/a/1", "/a/2", "/b/1", "/x", "/y", "/c/1", "/c/2"})
	})
	t.Run("returns the same array when nothing moves", func(t *testing.T) {
		tabs := []string{"/a/1", "/a/2", "/x", "/b/1", "/y", "/c/1", "/c/2"}
		groups := []*shared.TabGroup{testGroup("a", "/a/1", "/a/2"), testGroup("b", "/b/1"), testGroup("c", "/c/1", "/c/2")}
		sameTabs(t, moveGroupTabs(tabs, groups, "a", 2, false), tabs)
		sameTabs(t, moveGroupTabs(tabs, groups, "a", 1, true), tabs)
		sameTabs(t, moveGroupTabs(tabs, groups, "missing", 2, true), tabs)
	})
}

// TestWithMembership covers withMembership.
func TestWithMembership(t *testing.T) {
	t.Run("moves a repository between groups and out of them", func(t *testing.T) {
		groups := []*shared.TabGroup{testGroup("a", "/1", "/2"), testGroup("b", "/3")}
		checkModel(t, groupRepos(withMembership(groups, "/2", "b")), [][]string{{"/1"}, {"/3", "/2"}})
		checkModel(t, groupRepos(withMembership(groups, "/3", "")), [][]string{{"/1", "/2"}})
		if got := withMembership(groups, "/1", "a"); len(got) == 0 || got[0] != groups[0] {
			t.Error("unchanged membership replaced")
		}
	})
}

// TestSuggestionsAndFolders covers suggestions and folders.
func TestSuggestionsAndFolders(t *testing.T) {
	t.Run("suggests grouping open, ungrouped siblings of a new tab", func(t *testing.T) {
		tabs := []string{"/w/OverlayOn/api", "/w/Adar", "/w/OverlayOn/app"}
		checkModel(t, groupSuggestion(tabs, nil, tabs[2], "/Users/me"), &suggestedGroup{folder: "/w/OverlayOn", name: "OverlayOn", paths: []string{tabs[0], tabs[2]}})
		checkModel(t, groupSuggestion(tabs, nil, tabs[1], "/Users/me"), nil)
		checkModel(t, groupSuggestion(tabs, []*shared.TabGroup{testGroup("g", tabs[0])}, tabs[2], ""), nil)
		checkModel(t, groupSuggestion([]string{"/Users/me/a", "/Users/me/b"}, nil, "/Users/me/b", "/Users/me/"), nil)
	})
	t.Run("finds the saved group of a folder", func(t *testing.T) {
		g := testGroup("p", "/w/p/api", "/w/p/app")
		if groupForFolder([]*shared.TabGroup{g}, "/w/p/") != g {
			t.Error("saved group not returned")
		}
		checkModel(t, groupForFolder([]*shared.TabGroup{g}, "/w"), nil)
	})
	t.Run("handles paths and colours", func(t *testing.T) {
		checkModel(t, parentFolder("/w/p/api/"), "/w/p")
		checkModel(t, parentFolder("/api"), "")
		checkModel(t, folderName("/w/OverlayOn/"), "OverlayOn")
		checkModel(t, nextGroupColor(nil), "fern")
		g := testGroup("a")
		g.Color = "fern"
		checkModel(t, nextGroupColor([]*shared.TabGroup{g}), "moss")
	})
}
