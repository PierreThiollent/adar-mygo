package main

import (
	"maps"
	"path"
	"slices"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// menuRecent creates recent repositories in descending order of recency.
func menuRecent(paths ...string) []shared.RecentRepo {
	var repos []shared.RecentRepo
	for i, p := range paths {
		repos = append(repos, shared.RecentRepo{Path: p, Name: path.Base(p), LastOpened: int64(100 - i)})
	}
	return repos
}

// menuSettings includes one closed group member and an ungrouped tab.
func menuSettings() shared.AppSettings {
	return shared.AppSettings{OpenTabs: []string{"/w/api", "/w/app", "/w/adar"}, TabGroups: []shared.TabGroup{{ID: "g1", Name: "OBSFootball", Color: "sea", Repos: []string{"/w/api", "/w/app", "/w/landing"}}}}
}

// menuProjectNames projects section contents in display order.
func menuProjectNames(sections []projectSection) [][]string {
	out := make([][]string, len(sections))
	for i, s := range sections {
		for _, p := range s.projects {
			out[i] = append(out[i], p.name)
		}
	}
	return out
}

// menuCommits models local and upstream histories diverging from base.
func menuCommits() []shared.Commit {
	commit := func(sha string, parents ...string) shared.Commit {
		return shared.Commit{SHA: sha, ShortSHA: sha, Parents: parents, AuthorName: "A", AuthorEmail: "a@x", CommitterName: "A", CommitterEmail: "a@x", Subject: "subject " + sha}
	}
	return []shared.Commit{commit("in2", "in1"), commit("local", "base"), commit("in1", "base"), commit("base")}
}

// TestPickProject covers pickProject.
func TestPickProject(t *testing.T) {
	t.Run("prefers the pinned project, then the active tab, the first tab and the latest recent repository", func(t *testing.T) {
		r := menuRecent("/r/one", "/r/two")
		s := shared.AppSettings{ActiveTab: new("/a"), OpenTabs: []string{"/t"}}
		checkModel(t, pickProject("/p", s, r), "/p")
		checkModel(t, pickProject("", s, r), "/a")
		s.ActiveTab = nil
		checkModel(t, pickProject("", s, r), "/t")
		s.OpenTabs = nil
		checkModel(t, pickProject("", s, r), "/r/one")
		checkModel(t, pickProject("", s, nil), "")
	})
}

// TestProjectSections covers projectSections.
func TestProjectSections(t *testing.T) {
	t.Run("lists groups first, then the other tabs and recent repositories once each", func(t *testing.T) {
		sections := projectSections(menuSettings(), menuRecent("/w/adar", "/w/dotfiles", "/w/api"), "")
		checkModel(t, menuProjectNames(sections), [][]string{{"api", "app", "landing"}, {"adar", "dotfiles"}})
		if len(sections) != 2 {
			t.Fatalf("got %d sections", len(sections))
		}
		checkModel(t, sections[0].title, "OBSFootball")
		checkModel(t, sections[1].title, "Other repositories")
		checkModel(t, sections[0].color, "sea")
		checkModel(t, sections[1].color, "")
	})
	t.Run("filters by project name, or keeps a whole group whose name matches", func(t *testing.T) {
		s := menuSettings()
		checkModel(t, menuProjectNames(projectSections(s, menuRecent("/w/dotfiles"), "DOT")), [][]string{{"dotfiles"}})
		checkModel(t, menuProjectNames(projectSections(s, nil, "obs")), [][]string{{"api", "app", "landing"}})
		checkModel(t, len(projectSections(s, nil, "zzz")), 0)
	})
	t.Run("calls the list plainly \"Repositories\" without groups", func(t *testing.T) {
		sections := projectSections(shared.AppSettings{OpenTabs: []string{"/w/a"}}, nil, "")
		if len(sections) == 0 {
			t.Fatal("missing repositories section")
		}
		checkModel(t, sections[0].title, "Repositories")
	})
}

// TestGroupOf covers groupOf.
func TestGroupOf(t *testing.T) {
	t.Run("finds the group of a repository", func(t *testing.T) {
		s := shared.AppSettings{TabGroups: []shared.TabGroup{{ID: "g1", Name: "OBSFootball", Color: "sea", Repos: []string{"/w/api"}}}}
		checkModel(t, menuGroupOf(s, "/w/api"), &menuGroup{name: "OBSFootball", color: "sea"})
		checkModel(t, menuGroupOf(s, "/w/other"), nil)
	})
}

// TestIncomingShas covers incomingShas.
func TestIncomingShas(t *testing.T) {
	t.Run("returns the upstream commits HEAD does not contain", func(t *testing.T) {
		checkModel(t, slices.Sorted(maps.Keys(incomingSHAs(menuCommits(), "local", "in2"))), []string{"in1", "in2"})
	})
	t.Run("is empty without an upstream, when both point at the same commit, or when HEAD is ahead", func(t *testing.T) {
		commits := menuCommits()
		checkModel(t, len(incomingSHAs(commits, "local", "")), 0)
		checkModel(t, len(incomingSHAs(commits, "in2", "in2")), 0)
		checkModel(t, len(incomingSHAs(commits, "in2", "in1")), 0)
	})
	t.Run("ignores commits that were not loaded", func(t *testing.T) {
		checkModel(t, slices.Sorted(maps.Keys(incomingSHAs(menuCommits()[:1], "local", "in2"))), []string{"in2"})
	})
}

// TestBadgesOf covers badgesOf.
func TestBadgesOf(t *testing.T) {
	t.Run("counts staged and unstaged changes together", func(t *testing.T) {
		status := shared.WorkingStatus{Staged: []shared.FileChange{{Path: "a", Status: "modified"}}, Unstaged: []shared.FileChange{{Path: "b", Status: "untracked"}, {Path: "c", Status: "modified"}}, Branch: new("main"), Upstream: new("origin/main"), Ahead: 2, Behind: 1}
		checkModel(t, badgesOf(status), projectBadges{behind: 1, ahead: 2, changes: 3, conflicts: 0})
	})
}

// TestShortAgeFetchedLabel covers shortAge / fetchedLabel.
func TestShortAgeFetchedLabel(t *testing.T) {
	t.Run("keeps ages short for the graph column", func(t *testing.T) {
		const now int64 = 1_800_000_000_000
		for _, tc := range []struct {
			age  int64
			want string
		}{{20, "now"}, {5 * 60, "5 min"}, {3 * 3600, "3 h"}, {30 * 3600, "yesterday"}, {4 * 86400, "4 d"}, {21 * 86400, "3 w"}} {
			if got := shortAge(now/1000-tc.age, now); got != tc.want {
				t.Errorf("age %d seconds = %q, want %q", tc.age, got, tc.want)
			}
		}
	})
	t.Run("says when the project was last fetched", func(t *testing.T) {
		const now int64 = 1_800_000_000_000
		checkModel(t, fetchedLabel(nil, now), "not fetched yet")
		checkModel(t, fetchedLabel(new(now-10_000), now), "fetched just now")
		checkModel(t, fetchedLabel(new(now-2*60_000), now), "fetched 2 min ago")
	})
}
