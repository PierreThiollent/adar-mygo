package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
)

// contentSource identifies one revision of a file and an optional fallback.
type contentSource struct {
	path             string
	rev, fallbackRev shared.ContentRev
}

// diffSources represents the two sides, either of which may be absent.
type diffSources struct{ old, new *contentSource }

// stillChanged checks the corresponding staged or unstaged list.
func stillChanged(status *shared.WorkingStatus, target shared.DiffTarget) bool {
	if status == nil {
		return true
	}
	has := func(files []shared.FileChange) bool {
		return slices.ContainsFunc(files, func(f shared.FileChange) bool { return f.Path == target.Path })
	}
	switch target.Kind {
	case shared.DiffUnstaged:
		return has(status.Unstaged)
	case shared.DiffStaged:
		return has(status.Staged)
	}
	return true
}

// describeTarget labels a comparison for the viewer.
func describeTarget(target shared.DiffTarget) string {
	switch target.Kind {
	case shared.DiffUnstaged:
		return "Unstaged changes"
	case shared.DiffStaged:
		return "Staged changes"
	case shared.DiffCommit:
		return "commit " + shortRev(target.SHA)
	case shared.DiffCompare:
		return shortRev(target.From) + " ↔ " + shortRev(target.To)
	case shared.DiffStash:
		return fmt.Sprintf("stash@{%d}", deref(target.Index))
	}
	return ""
}

// shortRev abbreviates commit hashes while preserving ref names.
func shortRev(rev string) string {
	if shaPattern.MatchString(rev) {
		return rev[:7]
	}
	return rev
}

var shaPattern = regexp.MustCompile(`(?i)^[0-9a-f]{7,64}$`)

// contentSources locates old and new contents across renames.
func contentSources(target shared.DiffTarget, diff shared.FileDiff) diffSources {
	oldPath := diff.OldPath
	if oldPath == "" {
		oldPath = cmp.Or(target.OldPath, target.Path)
	}
	var oldRev, newRev, fallback shared.ContentRev
	switch target.Kind {
	case shared.DiffUnstaged:
		oldRev, newRev = shared.ContentRevIndex, shared.ContentRevWorktree
	case shared.DiffStaged:
		oldRev, newRev = "HEAD", shared.ContentRevIndex
	case shared.DiffCommit:
		oldRev, newRev = shared.ContentRev(target.SHA+"^"), shared.ContentRev(target.SHA)
	case shared.DiffCompare:
		oldRev, newRev = shared.ContentRev(target.From), shared.ContentRev(target.To)
	case shared.DiffStash:
		stash := fmt.Sprintf("stash@{%d}", deref(target.Index))
		// Untracked files of a stash live in its third parent.
		oldRev, newRev, fallback = shared.ContentRev(stash+"^1"), shared.ContentRev(stash), shared.ContentRev(stash+"^3")
	}
	var out diffSources
	if diff.Status != shared.FileStatusAdded && diff.Status != shared.FileStatusUntracked {
		out.old = &contentSource{path: oldPath, rev: oldRev}
	}
	if diff.Status != shared.FileStatusDeleted {
		out.new = &contentSource{path: target.Path, rev: newRev, fallbackRev: fallback}
	}
	return out
}

// formatBytes formats a human-readable file size.
func formatBytes(size int64) string {
	switch {
	case size < 1024:
		return fmt.Sprintf("%d B", size)
	case size < 10*1024:
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	case size < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(size)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
}
