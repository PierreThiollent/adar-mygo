package main

// The commit graph's context menus: commit rows, a multi-selection, ref pills, stash rows, the WIP row and the
// column header. Every change goes through the user-level actions.

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// graphActions are the user-level actions the graph's menus run (actions/git and actions/worktrees).
type graphActions interface {
	Checkout(repo, ref string)
	CreateBranch(repo, at string)
	CreateTag(repo, at string)
	CherryPick(repo string, shas []string)
	Revert(repo string, shas []string)
	Reset(repo, to string)
	// StartInteractiveRebase rebases from base: a commit, or "ROOT" for the whole history.
	StartInteractiveRebase(repo, base string)
	CopyText(text string)
	OpenWorktree(repo, path string)
	RemoveWorktreeAt(repo, path string)
	ForgetMissingWorktrees(repo string)
}

// graphMenus builds the graph's menus over the open tabs.
type graphMenus struct {
	// Tab is the tab of a repository, nil when none is open.
	Tab     func(repo string) *repoTab
	Actions graphActions
	// WorktreeLocked reports whether the worktree at path is locked.
	WorktreeLocked func(repo, path string) bool
}

// refMenu is the menu of a ref pill.
func (g graphMenus) refMenu(repo string, p pill) []menuItem {
	// not ported
	return nil
}

// commitMenu is the menu of a commit row with its pills.
func (g graphMenus) commitMenu(repo string, c shared.Commit, pills []pill) []menuItem {
	// not ported
	return nil
}

// multiCommitMenu is the menu of several selected commits.
func (g graphMenus) multiCommitMenu(repo string, shas []string) []menuItem {
	// not ported
	return nil
}

// stashMenu is the menu of a stash row.
func (g graphMenus) stashMenu(repo string, s shared.Stash) []menuItem {
	// not ported
	return nil
}

// wipMenu is the menu of the WIP row.
func (g graphMenus) wipMenu(repo string) []menuItem {
	// not ported
	return nil
}

// headerMenu is the menu of the column header.
func (g graphMenus) headerMenu(repo string, resetWidths func()) []menuItem {
	// not ported
	return nil
}
