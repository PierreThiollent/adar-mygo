package main

import "github.com/PierreThiollent/adar-mygo/native/internal/shared"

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
	// not ported
	return false
}

// stillChanged checks the corresponding staged or unstaged list.
func stillChanged(status *shared.WorkingStatus, target shared.DiffTarget) bool {
	// not ported
	return false
}

// nextChangedSibling finds another file with changes after staging.
func nextChangedSibling(siblings []shared.DiffTarget, current shared.DiffTarget, status *shared.WorkingStatus) *shared.DiffTarget {
	// not ported
	return nil
}

// describeTarget labels a comparison for the viewer.
func describeTarget(target shared.DiffTarget) string {
	// not ported
	return ""
}

// shortRev abbreviates commit hashes while preserving ref names.
func shortRev(rev string) string {
	// not ported
	return ""
}

// contentSources locates old and new contents across renames.
func contentSources(target shared.DiffTarget, diff shared.FileDiff) diffSources {
	// not ported
	return diffSources{}
}

// diffBlameRev selects the revision to blame from a diff.
func diffBlameRev(target shared.DiffTarget) string {
	// not ported
	return ""
}

// imageMIME identifies an image format by extension.
func imageMIME(path string) string {
	// not ported
	return ""
}

// formatBytes formats a human-readable file size.
func formatBytes(size int64) string {
	// not ported
	return ""
}

// modeChangeText describes changes in file mode.
func modeChangeText(diff shared.FileDiff) string {
	// not ported
	return ""
}
