package main

import (
	"testing"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// TestGroupOf covers groupOf.
func TestGroupOf(t *testing.T) {
	t.Run("finds the group of a repository", func(t *testing.T) {
		s := shared.AppSettings{TabGroups: []shared.TabGroup{{ID: "g1", Name: "OBSFootball", Color: "sea", Repos: []string{"/w/api"}}}}
		checkModel(t, menuGroupOf(s, "/w/api"), &menuGroup{name: "OBSFootball", color: "sea"})
		checkModel(t, menuGroupOf(s, "/w/other"), nil)
	})
}

// TestBadgesOf covers badgesOf.
func TestBadgesOf(t *testing.T) {
	t.Run("counts staged and unstaged changes together", func(t *testing.T) {
		status := shared.WorkingStatus{Staged: []shared.FileChange{{Path: "a", Status: "modified"}}, Unstaged: []shared.FileChange{{Path: "b", Status: "untracked"}, {Path: "c", Status: "modified"}}, Branch: new("main"), Upstream: new("origin/main"), Ahead: 2, Behind: 1}
		checkModel(t, badgesOf(status), projectBadges{behind: 1, ahead: 2, changes: 3, conflicts: 0})
	})
}
