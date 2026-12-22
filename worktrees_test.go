package main

import (
	"testing"
)

// TestWorktrees covers worktrees.
func TestWorktrees(t *testing.T) {
	t.Run("proposes a folder next to the main one, named after the branch", func(t *testing.T) {
		checkModel(t, worktreeFolder("/Users/me/Projects/widgets", "feat/saved-cards", 1), "/Users/me/Projects/widgets-saved-cards")
		checkModel(t, worktreeFolder("/Users/me/Projects/widgets", "hotfix/round prices!", 2), "/Users/me/Projects/widgets-round-prices-2")
		checkModel(t, worktreeFolder("C:\\code\\widgets", "pr/41", 1), "C:\\code\\widgets-41")
	})
}
