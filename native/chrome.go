package main

// The window's chrome, pure: tab reordering, progress and busy labels, version and path formatting, tab hints.

// reorderIndex is where a tab dragged from from lands when dropped on over, on its right half when after.
func reorderIndex(from, over int, after bool) int {
	// not ported
	return 0
}

// progressState is what a long git operation reports.
type progressState struct {
	Message string
	// RepoPath is the repository it runs in, "" for global operations (a clone).
	RepoPath string
	// Percent is nil when unknown.
	Percent *float64
}

// progressEntry is an operation's progress with its id.
type progressEntry struct {
	OpID  string
	State progressState
}

// pickProgress is the latest progress of the active repository or of a global operation; ok is false when none.
// ids lists the operations in the order they started.
func pickProgress(progress map[string]progressState, ids []string, activePath string) (progressEntry, bool) {
	// not ported
	return progressEntry{}, false
}

// latestProgressWithPrefix is the latest progress whose id starts with prefix; ok is false when none.
func latestProgressWithPrefix(progress map[string]progressState, ids []string, prefix string) (progressState, bool) {
	// not ported
	return progressState{}, false
}

// busyLabelsFor is the labels of the busy operations of the active repository ("" for none) and of global ones.
// busy maps "kind:repo" (or "kind:opId" for global ones) to a label; keys lists them in order.
func busyLabelsFor(busy map[string]string, keys []string, activePath string) []string {
	// not ported
	return nil
}

// isBusyFor reports whether an operation of kind runs in repo.
func isBusyFor(busy map[string]string, kind, repo string) bool {
	// not ported
	return false
}

// formatGitVersion is the version in git --version's answer, "" when there is none.
func formatGitVersion(raw string) string {
	// not ported
	return ""
}

// toUnixSeconds is a timestamp in seconds, given in seconds or milliseconds.
func toUnixSeconds(ts int64) int64 {
	// not ported
	return 0
}

// tildify writes path under the home folder with ~; homeDir "" leaves it as is.
func tildify(path, homeDir string) string {
	// not ported
	return ""
}

// namedPath is a repository's path and name.
type namedPath struct {
	Path string
	Name string
}

// distinctParents is, for repositories sharing a name, the nearest parent folders that tell them apart, by path.
func distinctParents(entries []namedPath) map[string]string {
	// not ported
	return nil
}

// tabHints is the folder hint of each tab: as distinctParents, but tabs of a group need none unless two of them
// share a name. groups lists each group's repositories.
func tabHints(tabs []namedPath, groups [][]string) map[string]string {
	// not ported
	return nil
}

// headView is what headLabel reads of HEAD.
type headView struct {
	Branch   string
	Detached bool
	SHA      string
	Unborn   bool
}

// headLabel is HEAD in the status bar; head nil is not read yet.
func headLabel(head *headView) string {
	// not ported
	return ""
}

// clampConsoleHeight keeps the git console between its minimum and most of the window.
func clampConsoleHeight(h, windowHeight float64) float64 {
	// not ported
	return 0
}

// badgeCount is a count on a badge: "" for none, "99+" past 99.
func badgeCount(n int) string {
	// not ported
	return ""
}
