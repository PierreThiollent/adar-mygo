package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// diffCenterView projects the fields needed to guard asynchronous navigation.
// The shared sameTarget comparison lives in detailstargets.go.
type diffCenterView struct {
	kind, path string
	target     *shared.DiffTarget
}

// contentSource identifies one revision of a file and an optional fallback.
type contentSource struct {
	path             string
	rev, fallbackRev shared.ContentRev
}

// diffSources represents the two sides, either of which may be absent.
type diffSources struct{ old, new *contentSource }

// viewShowsTarget checks that the user has not navigated away.
func viewShowsTarget(view *diffCenterView, target shared.DiffTarget) bool {
	return view != nil && view.kind == "diff" && view.target != nil && sameTarget(view.target, &target)
}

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

// nextChangedSibling finds another file with changes after staging.
func nextChangedSibling(siblings []shared.DiffTarget, current shared.DiffTarget, status *shared.WorkingStatus) *shared.DiffTarget {
	idx := slices.IndexFunc(siblings, func(s shared.DiffTarget) bool { return sameTarget(&s, &current) })
	ok := func(s shared.DiffTarget) bool { return !sameTarget(&s, &current) && stillChanged(status, s) }
	for i := idx + 1; i < len(siblings); i++ {
		if ok(siblings[i]) {
			return &siblings[i]
		}
	}
	for i := min(idx, len(siblings)) - 1; i >= 0; i-- {
		if ok(siblings[i]) {
			return &siblings[i]
		}
	}
	return nil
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

// diffBlameRev selects the revision to blame from a diff.
func diffBlameRev(target shared.DiffTarget) string {
	switch target.Kind {
	case shared.DiffCommit:
		return target.SHA
	case shared.DiffCompare:
		return target.To
	case shared.DiffStash:
		return fmt.Sprintf("stash@{%d}", deref(target.Index))
	}
	return ""
}

// imageMIME identifies an image format by extension.
func imageMIME(path string) string {
	ext := strings.ToLower(path[strings.LastIndex(path, ".")+1:])
	if m, ok := imageMIMEs[ext]; ok {
		return m
	}
	return "application/octet-stream"
}

var imageMIMEs = map[string]string{
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif", "webp": "image/webp",
	"avif": "image/avif", "bmp": "image/bmp", "ico": "image/x-icon", "cur": "image/x-icon", "svg": "image/svg+xml",
	"tif": "image/tiff", "tiff": "image/tiff", "apng": "image/apng", "heic": "image/heic",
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

// modeChangeText describes changes in file mode.
func modeChangeText(diff shared.FileDiff) string {
	if diff.OldMode != "" && diff.NewMode != "" && diff.OldMode != diff.NewMode {
		return "File mode changed from " + diff.OldMode + " to " + diff.NewMode
	}
	return ""
}
