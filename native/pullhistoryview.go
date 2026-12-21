package main

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type historyFilter struct {
	label string
	state shared.PullState
}

var pullHistoryFilters = []historyFilter{
	{"Inbox", ""}, {"All states", ""}, {"Open", "open"}, {"Drafts", "draft"}, {"Merged", "merged"}, {"Closed without merging", "closed"},
}

type pullHistoryEntry struct {
	source inboxSource
	page   shared.PullHistoryPage
	err    string
}

type inboxHistory struct {
	generation int
	pending    *ui.Signal[bool]
	entries    *ui.Signal[[]pullHistoryEntry]
}

func newInboxHistory() *inboxHistory {
	return &inboxHistory{pending: ui.NewSignal(false), entries: ui.NewSignalFunc([]pullHistoryEntry(nil), deepEqual[[]pullHistoryEntry])}
}

// historySources uses one worktree per hosted project and prefers the active one.
func (a *app) historySources(active string) []inboxSource {
	tabs := slices.Clone(a.tabs.Peek())
	if i := slices.IndexFunc(tabs, func(tab openTab) bool { return tab.Path == active }); i > 0 {
		tabs[0], tabs[i] = tabs[i], tabs[0]
	}
	seen := map[string]bool{}
	var out []inboxSource
	settings, connections := a.settings.Peek(), a.conns.Peek()
	for _, tab := range tabs {
		h, ok := repoHosting(tab.Info, knownServersOf(settings))
		if !ok || (h.Provider != shared.HostingProviderGithub && h.Provider != shared.HostingProviderGitlab) || !hostingOn(h, connections) {
			continue
		}
		id := fmt.Sprintf("%s:%s:%s/%s", h.Provider, h.Host, h.Owner, h.Name)
		if !seen[id] {
			out = append(out, inboxSource{repo: tab.Path, name: tab.Info.Name})
			seen[id] = true
		}
	}
	return out
}

func (a *app) startInboxHistory(h *inboxHistory, active string, filter historyFilter) {
	h.generation++
	gen := h.generation
	h.entries.Set(nil)
	sources := a.historySources(active)
	h.pending.Set(len(sources) > 0)
	if len(sources) == 0 {
		return
	}
	results := make([]pullHistoryEntry, len(sources))
	a.run(func() {
		// Keep the first requests bounded in concurrency, including on self-hosted GitLab.
		for i, source := range sources {
			page, err := a.b.PullHistory(source.repo, filter.state, "")
			results[i] = pullHistoryEntry{source: source, page: page, err: historyError(err)}
		}
	}, func() {
		if h.generation != gen {
			return
		}
		h.entries.Set(results)
		h.pending.Set(false)
	})
}

func historyError(err error) string {
	if err == nil {
		return ""
	}
	return shared.DescribeError(err)
}

func mergeHistoryPage(old, next shared.PullHistoryPage) shared.PullHistoryPage {
	pulls := slices.Clone(old.Pulls)
	seen := make(map[int]bool, len(pulls))
	for _, pr := range pulls {
		seen[pr.Number] = true
	}
	for _, pr := range next.Pulls {
		if !seen[pr.Number] {
			pulls = append(pulls, pr)
			seen[pr.Number] = true
		}
	}
	return shared.PullHistoryPage{Pulls: pulls, Next: next.Next}
}

func (a *app) moreInboxHistory(h *inboxHistory, filter historyFilter, i int) {
	entries := h.entries.Peek()
	if h.pending.Peek() || i >= len(entries) {
		return
	}
	gen, prev := h.generation, entries[i]
	h.pending.Set(true)
	var next shared.PullHistoryPage
	var err error
	a.run(func() { next, err = a.b.PullHistory(prev.source.repo, filter.state, prev.page.Next) }, func() {
		if h.generation != gen {
			return
		}
		entries := slices.Clone(h.entries.Peek())
		entries[i].err = historyError(err)
		if err == nil {
			entries[i].page = mergeHistoryPage(prev.page, next)
		}
		h.entries.Set(entries)
		h.pending.Set(false)
	})
}

func (a *app) inboxHistoryBody(active string, h *inboxHistory, mode historyFilter, filter string) {
	entries, pending := h.entries.Get(), h.pending.Get()
	if len(entries) == 0 {
		if pending {
			inboxEmpty("clock", "Loading pull request history…", "")
		} else {
			inboxEmpty("inbox", "No connected GitHub or GitLab repositories", "Open a repository with GitHub or GitLab enabled to browse its history.")
		}
		return
	}
	needle := strings.ToLower(strings.TrimSpace(filter))
	for i, entry := range entries {
		source := entry.source
		var rows []shared.PullRequest
		for _, pr := range entry.page.Pulls {
			if slices.ContainsFunc([]string{source.name, pr.Title, pr.Author, orStr(pr.AuthorName, ""), pr.HeadRef, pullRef(pr), strconv.Itoa(pr.Number)}, func(value string) bool { return strings.Contains(strings.ToLower(value), needle) }) {
				rows = append(rows, pr)
			}
		}
		ui.Column().Style(ibGroup).Children(func() {
			ui.Row().Style(ibHead).Children(func() { ui.Text(source.name) })
			for _, pr := range rows {
				ui.ButtonBase().Label(pullRef(pr) + " " + pr.Title).Style(ibRow).OnClick(func() { a.openHistoryPull(active, source, pr) }).Children(func() {
					pullStateIcon(pr.State, 14)
					ui.Text(pullRef(pr)).Style(s.Font(fontMono), s.TextColor(tk.Text3))
					ui.Text(pr.Title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
					ui.Text(stateLabel(pr)).Style(s.NoShrink(true), s.TextColor(tk.Text2))
					ui.Text(isoAgo(pr.UpdatedAt)).Style(s.Width(74), s.NoShrink(true), s.TextAlign(s.End), s.TextColor(tk.Text3))
				})
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(8, 12), s.FontSize(fsSM), s.TextColor(tk.Text2)).Children(func() {
				switch {
				case entry.err != "":
					ui.Text(entry.err).Style(s.Grow(1))
				case len(rows) == 0 && entry.page.Next != "":
					ui.Text("No matches on the pages loaded so far.").Style(s.Grow(1))
				case len(rows) == 0:
					ui.Text("No matching pull requests.").Style(s.Grow(1))
				}
				if entry.err != "" || entry.page.Next != "" {
					label := "Load more"
					if entry.err != "" {
						label = "Retry"
					}
					ui.Button(label).Disabled(pending).OnClick(func() { a.moreInboxHistory(h, mode, i) })
				}
			})
		})
	}
}

// Only requests the user opens become available to the details panel; never feed history into the graph or inbox.
func (a *app) openHistoryPull(active string, source inboxSource, pr shared.PullRequest) {
	repo := source.repo
	m := maps.Clone(a.pulls.Peek())
	st := m[repo]
	st.Historical = maps.Clone(st.Historical)
	if st.HistoryData == nil {
		if h, ok := repoHosting(a.tabInfo(repo), knownServersOf(a.settings.Peek())); ok {
			st.HistoryData = &shared.RepoPullRequests{Provider: h.Provider, Host: h.Host, Owner: h.Owner, Name: h.Name, Remote: h.Remote}
		}
	}
	if st.Historical == nil {
		st.Historical = map[int]shared.PullRequest{}
	}
	st.Historical[pr.Number] = pr
	m[repo] = st
	a.pulls.Set(m)
	a.showInboxPull(active, repo, pr.Number)
}

// Return to the destination's graph so an old review or inbox cannot hide the selected request.
func (a *app) showInboxPull(active, repo string, number int) {
	if repo != active {
		a.closeInbox(active)
	}
	a.showGraph(repo)
	a.active.Set(repo)
	a.selectPull(repo, number)
}

func findRepoPull(st repoPulls, number int) (shared.PullRequest, bool) {
	if st.Data != nil {
		if i := slices.IndexFunc(st.Data.Pulls, func(pr shared.PullRequest) bool { return pr.Number == number }); i >= 0 {
			return st.Data.Pulls[i], true
		}
	}
	pr, ok := st.Historical[number]
	return pr, ok
}
