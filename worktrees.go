package main

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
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
