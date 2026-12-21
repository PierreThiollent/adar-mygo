package main

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var worktreeSeparators = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// worktreeFolder suggests a sibling folder for a branch, numbering retries from two.
func worktreeFolder(main, branch string, attempt int) string {
	last := branch[strings.LastIndexByte(branch, '/')+1:]
	slug := worktreeSeparators.ReplaceAllString(cmp.Or(last, branch), "-")
	slug = strings.TrimRight(strings.TrimLeft(slug, "-."), "-")
	sep := "/"
	if strings.Contains(main, "\\") && !strings.Contains(main, "/") {
		sep = "\\"
	}
	folder := parentFolder(main) + sep + folderName(main) + "-" + cmp.Or(slug, "worktree")
	if attempt > 1 {
		folder += "-" + strconv.Itoa(attempt)
	}
	return folder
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
	ids := []string{"local", "remote"}
	if pullsLoading {
		ids = append(ids, "pulls")
	}
	if data != nil {
		ids = append(ids, "worktrees")
	}
	ids = append(ids, "tags", "stashes")
	if len(refs.Submodules) > 0 {
		ids = append(ids, "submodules")
	}
	return ids
}

// sidebarWorktreeRows projects the filtered, flattened sidebar for the worktrees section.
func sidebarWorktreeRows(refs shared.RefsResult, data *sidebarWorktrees, filter string) []sidebarWorktreeRow {
	if data == nil {
		return nil
	}
	section := sidebarWorktreeRow{kind: "section", id: "worktrees", title: "Worktrees"}
	filter = strings.ToLower(strings.TrimSpace(filter))
	if len(data.list) < 2 {
		if filter != "" {
			return nil
		}
		return []sidebarWorktreeRow{section, {kind: "hint", text: "No other worktrees"}}
	}

	section.count = len(data.list)
	rows := []sidebarWorktreeRow{section}
	for _, tree := range data.list {
		branch := derefString(tree.Branch)
		search := strings.ToLower(tree.Name + " " + branch + " " + tree.Path)
		if !strings.Contains(search, filter) {
			continue
		}
		row := sidebarWorktreeRow{kind: "worktree", label: tree.Name}
		if pr, ok := data.merged[branch]; ok && branch != "" && !tree.IsMain && !tree.IsCurrent {
			row.merged = &pr
		}
		rows = append(rows, row)
	}
	if len(rows) == 1 {
		return nil
	}
	return rows
}
