package main

import (
	"fmt"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// projectEntry identifies a repository in the menu bar switcher.
type projectEntry struct{ path, name string }

// projectSection groups switcher entries under an optionally coloured title.
type projectSection struct {
	id, title string
	color     shared.GroupColor
	projects  []projectEntry
}

// menuGroup describes the current project's group.
type menuGroup struct {
	name  string
	color shared.GroupColor
}

// projectBadges holds the branch and working tree counts.
type projectBadges struct{ behind, ahead, changes, conflicts int }

// pickProject resolves the pinned project or the best available fallback.
func pickProject(pinned string, settings shared.AppSettings, recent []shared.RecentRepo) string {
	// not ported
	return ""
}

// projectSections lists matching repositories without duplicates.
func projectSections(settings shared.AppSettings, recent []shared.RecentRepo, query string) []projectSection {
	// not ported
	return nil
}

// menuGroupOf looks up a saved repository group for the panel.
func menuGroupOf(settings shared.AppSettings, repo string) *menuGroup {
	// not ported
	return nil
}

// incomingSHAs finds loaded commits reachable only from upstream.
func incomingSHAs(commits []shared.Commit, head, upstream string) map[string]struct{} {
	if upstream == "" || upstream == head {
		return map[string]struct{}{}
	}
	parents := make(map[string][]string, len(commits))
	for _, c := range commits {
		parents[c.SHA] = c.Parents
	}
	reachable := func(start string) map[string]struct{} {
		seen := make(map[string]struct{})
		stack := []string{start}
		for len(stack) > 0 {
			last := len(stack) - 1
			sha := stack[last]
			stack = stack[:last]
			if _, visited := seen[sha]; visited {
				continue
			}
			if previous, loaded := parents[sha]; loaded {
				seen[sha] = struct{}{}
				stack = append(stack, previous...)
			}
		}
		return seen
	}
	incoming := reachable(upstream)
	for sha := range reachable(head) {
		delete(incoming, sha)
	}
	return incoming
}

// badgesOf summarises the working tree for the project row.
func badgesOf(status shared.WorkingStatus) projectBadges {
	return projectBadges{
		behind:    status.Behind,
		ahead:     status.Ahead,
		changes:   len(status.Staged) + len(status.Unstaged),
		conflicts: len(status.Conflicted),
	}
}

// shortAge formats a commit timestamp relative to now in milliseconds.
func shortAge(ts shared.UnixSeconds, now int64) string {
	seconds := now/1000 - ts
	days := seconds / 86400
	switch {
	case seconds < 60:
		return "now"
	case seconds < 3600:
		return fmt.Sprintf("%d min", seconds/60)
	case days == 0:
		return fmt.Sprintf("%d h", seconds/3600)
	case days == 1:
		return "yesterday"
	case days < 14:
		return fmt.Sprintf("%d d", days)
	case days < 60:
		return fmt.Sprintf("%d w", days/7)
	default:
		return time.Unix(ts, 0).Format("Jan 2006")
	}
}

// fetchedLabel describes the optional last fetch time, both times in milliseconds.
func fetchedLabel(at *int64, now int64) string {
	if at == nil || *at == 0 {
		return "not fetched yet"
	}
	age := shortAge(*at/1000, now)
	switch age {
	case "now":
		return "fetched just now"
	case "yesterday":
		return "fetched yesterday"
	default:
		return "fetched " + age + " ago"
	}
}
