package main

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The window's chrome, pure: tab reordering, progress and busy labels, version and path formatting, tab hints.

// reorderIndex is where a tab dragged from from lands when dropped on over, on its right half when after.
func reorderIndex(from, over int, after bool) int {
	insertion := over
	if after {
		insertion++
	}
	if insertion > from {
		return insertion - 1
	}
	return insertion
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
	var found progressEntry
	ok := false
	for _, id := range ids {
		state, has := progress[id]
		if has && (state.RepoPath == "" || state.RepoPath == activePath || strings.HasPrefix(id, "clone")) {
			found, ok = progressEntry{OpID: id, State: state}, true
		}
	}
	return found, ok
}

// latestProgressWithPrefix is the latest progress whose id starts with prefix; ok is false when none.
func latestProgressWithPrefix(progress map[string]progressState, ids []string, prefix string) (progressState, bool) {
	var found progressState
	ok := false
	for _, id := range ids {
		if state, has := progress[id]; has && strings.HasPrefix(id, prefix) {
			found, ok = state, true
		}
	}
	return found, ok
}

// busyLabelsFor is the labels of the busy operations of the active repository ("" for none) and of global ones.
// busy maps "kind:repo" (or "kind:opId" for global ones) to a label; keys lists them in order.
func busyLabelsFor(busy map[string]string, keys []string, activePath string) []string {
	out := []string{}
	for _, key := range keys {
		label, has := busy[key]
		if !has {
			continue
		}
		_, target, _ := strings.Cut(key, ":")
		if activePath != "" && target == activePath || strings.HasPrefix(key, "clone:") {
			out = append(out, label)
		}
	}
	return out
}

// isBusyFor reports whether an operation of kind runs in repo.
func isBusyFor(busy map[string]string, kind, repo string) bool {
	_, ok := busy[kind+":"+repo]
	return ok
}

// formatGitVersion is the version in git --version's answer, "" when there is none.
func formatGitVersion(raw string) string {
	if raw == "" {
		return ""
	}
	if m := gitVersionNumberRe.FindString(raw); m != "" {
		return m
	}
	if strings.Contains(strings.ToLower(raw), "unknown") {
		return ""
	}
	return strings.TrimSpace(gitVersionPrefixRe.ReplaceAllString(raw, ""))
}

var (
	gitVersionNumberRe = regexp.MustCompile(`(?i)\d+\.\d+(?:\.\d+)?(?:\.[a-z0-9]+)*`)
	gitVersionPrefixRe = regexp.MustCompile(`(?i)^git version\s*`)
)

// toUnixSeconds is a timestamp in seconds, given in seconds or milliseconds.
func toUnixSeconds(ts int64) int64 {
	if ts > 1e12 {
		return ts / 1000
	}
	return ts
}

// tildify writes path under the home folder with ~; homeDir "" leaves it as is.
func tildify(path, homeDir string) string {
	if homeDir == "" {
		return path
	}
	home := strings.TrimRight(homeDir, "\\/")
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+"/") || strings.HasPrefix(path, home+"\\") {
		return "~" + path[len(home):]
	}
	return path
}

// namedPath is a repository's path and name.
type namedPath struct {
	Path string
	Name string
}

// distinctParents is, for repositories sharing a name, the nearest parent folders that tell them apart, by path.
func distinctParents(entries []namedPath) map[string]string {
	var names []string
	groups := map[string][]string{}
	for _, e := range entries {
		if _, seen := groups[e.Name]; !seen {
			names = append(names, e.Name)
		}
		if !slices.Contains(groups[e.Name], e.Path) {
			groups[e.Name] = append(groups[e.Name], e.Path)
		}
	}
	out := map[string]string{}
	for _, name := range names {
		paths := groups[name]
		if len(paths) < 2 {
			continue
		}
		parents := make([][]string, len(paths))
		maxDepth := 1
		for i, p := range paths {
			seg := pathSegments(p)
			parents[i] = seg[:max(0, len(seg)-1)]
			maxDepth = max(maxDepth, len(parents[i]))
		}
		var labels []string
		for depth := 1; depth <= maxDepth; depth++ {
			labels = make([]string, len(parents))
			seen := map[string]bool{}
			for i, seg := range parents {
				label := strings.Join(seg[max(0, len(seg)-depth):], "/")
				if label == "" {
					label = "/"
				}
				labels[i] = label
				seen[label] = true
			}
			if len(seen) == len(labels) {
				break
			}
		}
		for i, p := range paths {
			out[p] = labels[i]
		}
	}
	return out
}

// pathSegments are the folders of a path, / or \\ separated.
func pathSegments(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
}

// tabHints is the folder hint of each tab: as distinctParents, but tabs of a group need none unless two of them
// share a name. groups lists each group's repositories.
func tabHints(tabs []namedPath, groups [][]string) map[string]string {
	groupOf := map[string]int{}
	for i, g := range groups {
		for _, p := range g {
			groupOf[p] = i
		}
	}
	out := map[string]string{}
	for p, hint := range distinctParents(tabs) {
		if _, grouped := groupOf[p]; !grouped {
			out[p] = hint
		}
	}
	for i := range groups {
		var members []namedPath
		for _, t := range tabs {
			if g, ok := groupOf[t.Path]; ok && g == i {
				members = append(members, t)
			}
		}
		for p, hint := range distinctParents(members) {
			out[p] = hint
		}
	}
	return out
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
	switch {
	case head == nil:
		return "…"
	case head.Branch != "":
		return head.Branch
	case head.Detached && head.SHA != "":
		return "detached HEAD"
	}
	return "no branch"
}

// clampConsoleHeight keeps the git console between its minimum and most of the window.
func clampConsoleHeight(h, windowHeight float64) float64 {
	most := math.Max(160, math.Floor(windowHeight*0.8))
	return math.Round(math.Max(120, math.Min(most, h)))
}

// badgeCount is a count on a badge: "" for none, "99+" past 99.
func badgeCount(n int) string {
	switch {
	case n <= 0:
		return ""
	case n > 99:
		return "99+"
	}
	return strconv.Itoa(n)
}
