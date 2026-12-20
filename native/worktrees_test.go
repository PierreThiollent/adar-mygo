package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// testWorktree builds a linked worktree or the main widgets checkout.
func testWorktree(name string) shared.Worktree {
	main := name == "widgets"
	branch := "feat/" + name
	if main {
		branch = "main"
	}
	return shared.Worktree{Path: "/p/" + name, Name: name, Branch: &branch, SHA: new(strings.Repeat("a", 40)), IsMain: main, IsCurrent: main, Changes: new(int), ChangedFiles: []string{}}
}

// TestWorktrees covers worktrees.
func TestWorktrees(t *testing.T) {
	t.Run("proposes a folder next to the main one, named after the branch", func(t *testing.T) {
		checkModel(t, worktreeFolder("/Users/me/Projects/widgets", "feat/saved-cards", 1), "/Users/me/Projects/widgets-saved-cards")
		checkModel(t, worktreeFolder("/Users/me/Projects/widgets", "hotfix/round prices!", 2), "/Users/me/Projects/widgets-round-prices-2")
		checkModel(t, worktreeFolder("C:\\code\\widgets", "pr/41", 1), "C:\\code\\widgets-41")
	})
	t.Run("shows the Worktrees section once loaded (empty until there is another one), with merged ones marked", func(t *testing.T) {
		refs := shared.RefsResult{Head: shared.HeadInfo{SHA: new(strings.Repeat("a", 40)), Branch: new("main")}}
		if slices.Contains(sidebarSectionIDs(refs, false, nil), "worktrees") {
			t.Error("shown before loading")
		}
		data := &sidebarWorktrees{list: []shared.Worktree{testWorktree("widgets")}}
		alone := sidebarWorktreeRows(refs, data, "")
		var counts []int
		hint := false
		for _, r := range alone {
			if r.kind == "section" && r.id == "worktrees" {
				counts = append(counts, r.count)
			}
			if r.kind == "hint" && r.text == "No other worktrees" {
				hint = true
			}
		}
		checkModel(t, counts, []int{0})
		checkModel(t, hint, true)
		checkModel(t, sidebarSectionIDs(refs, true, data), []string{"local", "remote", "pulls", "worktrees", "tags", "stashes"})
		old := testWorktree("old")
		old.Missing = true
		data.list = append(data.list, testWorktree("review"), old)
		data.merged = map[string]shared.PullRequest{"feat/review": {Number: 41, Provider: "github", State: "merged"}}
		var labels []string
		var numbers []int
		section := false
		for _, r := range sidebarWorktreeRows(refs, data, "") {
			if r.kind == "section" && r.id == "worktrees" {
				section = true
				checkModel(t, r.title, "Worktrees")
				checkModel(t, r.count, 3)
			}
			if r.kind == "worktree" {
				labels = append(labels, r.label)
				n := 0
				if r.merged != nil {
					n = r.merged.Number
				}
				numbers = append(numbers, n)
			}
		}
		checkModel(t, section, true)
		checkModel(t, labels, []string{"widgets", "review", "old"})
		checkModel(t, numbers, []int{0, 41, 0})
		found := sidebarWorktreeRows(refs, &sidebarWorktrees{list: data.list[:2]}, "feat/review")
		checkModel(t, slices.ContainsFunc(found, func(r sidebarWorktreeRow) bool { return r.kind == "worktree" && r.label == "review" }), true)
	})
}
