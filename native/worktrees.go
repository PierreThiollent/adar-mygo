package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

// worktreeFolder suggests a sibling folder for a branch, numbering retries from two.
func worktreeFolder(main, branch string, attempt int) string {
	// not ported
	return ""
}

// sidebarWorktrees holds the loaded list and merged requests by branch.
type sidebarWorktrees struct {
	list   []shared.Worktree
	merged map[string]shared.PullRequest
}

// sidebarWorktreeRow projects the section, hint and worktree rows of the sidebar tree.
type sidebarWorktreeRow struct {
	kind, id, title, text, label string
	count                        int
	merged                       *shared.PullRequest
}

// sidebarSectionIDs reports section order while pull requests are loading or disabled.
func sidebarSectionIDs(refs shared.RefsResult, pullsLoading bool, data *sidebarWorktrees) []string {
	// not ported
	return nil
}

// sidebarWorktreeRows projects the filtered, flattened sidebar for the worktrees section.
func sidebarWorktreeRows(refs shared.RefsResult, data *sidebarWorktrees, filter string) []sidebarWorktreeRow {
	// not ported
	return nil
}
