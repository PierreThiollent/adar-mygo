package main

// Notifications of what agents did in the open repositories (src/renderer/src/components/agents/model.ts): commits
// and pushes Adar did not make, unless their tab is in front while Adar is; more than three become one.

import (
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// settingsGroupOf is the tab group of the settings path belongs to, nil for none.
func settingsGroupOf(groups []shared.TabGroup, path string) *shared.TabGroup {
	for i := range groups {
		for _, r := range groups[i].Repos {
			if r == path {
				return &groups[i]
			}
		}
	}
	return nil
}

// noticesFor filters and groups commit and push notifications. Each says what happened and on which branch, then
// where: the tab group and the repository, a linked worktree's folder when it says more than the branch, the agent.
func noticesFor(events []shared.AgentEvent, s shared.AppSettings, front string, repoName func(string) string) []shared.AgentNotice {
	if !s.NotifyAgentCommits {
		return nil
	}
	var out []shared.AgentNotice
	var kinds, repos []string
	for _, e := range events {
		if e.Own || e.Path == front {
			continue
		}
		repo := repoName(e.Repo)
		folder := e.Path[strings.LastIndexAny(e.Path, "/\\")+1:]
		if folder == "" {
			folder = e.Path
		}
		group := settingsGroupOf(s.TabGroups, e.Path)
		if group == nil {
			group = settingsGroupOf(s.TabGroups, e.Repo)
		}
		branch := ""
		if e.Branch != nil {
			branch = *e.Branch
		}
		// Without a branch the title names the folder.
		var parts []string
		if group != nil {
			parts = append(parts, group.Name+" › "+repo)
		} else {
			parts = append(parts, repo)
		}
		if branch != "" && !e.IsMain && folder != repo && folder != branch {
			parts = append(parts, folder)
		}
		if e.Agent != nil && *e.Agent != "" {
			parts = append(parts, "with "+*e.Agent)
		}
		subtitle := strings.Join(parts, " · ")
		if e.Kind == shared.AgentEventCommit {
			if len(e.Commits) == 0 {
				continue
			}
			first := e.Commits[0]
			more := ""
			if len(e.Commits) > 1 {
				more = " and " + strconv.Itoa(len(e.Commits)-1) + " more"
			}
			title := "Committed in " + folder
			if branch != "" {
				title = "Committed to " + branch
			}
			out = append(out, shared.AgentNotice{Title: title, Subtitle: subtitle, Body: first.Subject + more + " · " + pluralize(e.Files, "file", "files"),
				Open: shared.AgentOpen{Path: e.Path, Repo: e.Repo, View: shared.AgentViewCommit, SHA: first.SHA}})
			kinds = append(kinds, "committed")
		} else {
			more := ""
			if e.Subject != "" && e.Count > 1 {
				more = " and " + strconv.Itoa(e.Count-1) + " more"
			}
			count := ""
			if e.Count > 0 {
				count = pluralize(e.Count, "commit", "commits") + " "
			}
			out = append(out, shared.AgentNotice{Title: "Pushed " + count + "to " + e.Upstream, Subtitle: subtitle, Body: e.Subject + more,
				Open: shared.AgentOpen{Path: e.Path, Repo: e.Repo, View: shared.AgentViewChanges}})
			kinds = append(kinds, "pushed")
		}
		if !slicesContains(repos, repo) {
			repos = append(repos, repo)
		}
	}
	if len(out) <= 3 {
		return out
	}
	var order []string
	counts := map[string]int{}
	for _, k := range kinds {
		if counts[k] == 0 {
			order = append(order, k)
		}
		counts[k]++
	}
	var body []string
	for _, k := range order {
		body = append(body, strconv.Itoa(counts[k])+" "+k)
	}
	subtitle := strings.Join(repos, " and ")
	if len(repos) > 2 {
		subtitle = strings.Join(repos[:2], ", ") + " and " + strconv.Itoa(len(repos)-2) + " more"
	}
	return []shared.AgentNotice{{
		Title:    strconv.Itoa(len(out)) + " commits and pushes while you were away",
		Subtitle: subtitle,
		Body:     strings.Join(body, ", "),
		Open:     shared.AgentOpen{Path: out[0].Open.Path, Repo: out[0].Open.Repo, View: shared.AgentViewChanges},
	}}
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
