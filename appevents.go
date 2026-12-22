package main

// What reaches the window from outside: the changes of an open repository (git run elsewhere, files edited by an
// agent), Adar coming back to the front, the commits agents make (src/renderer/src/hooks/useAppEffects.ts and
// components/agents/agentStore.ts).

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/PierreThiollent/adar-mygo/internal/shared"
	"github.com/egoist/mygo/ui"
)

// Changes of a repository arrive in bursts: they are gathered for refreshDelay. The repositories whose agents are
// followed settle for watchDelay, as the tabs restored at start.
const (
	refreshDelay = 250 * time.Millisecond
	watchDelay   = 300 * time.Millisecond
)

// onRepoChanged reads an open repository again after a change Adar was told of: everything when its refs moved, else
// its working tree's status.
func (a *app) onRepoChanged(repo string, scopes []shared.RepoChangeScope) {
	if a.window == nil || a.repoTab(repo) == nil {
		return
	}
	if t := a.reviewFor.Peek()[repo]; t != nil && t.Number == ownWork {
		m := maps.Clone(a.workChanged.Peek())
		m[repo] = time.Now()
		a.workChanged.Set(m)
	}
	all, waiting := a.changed[repo]
	a.changed[repo] = all || slices.Contains(scopes, shared.ChangedRefs)
	if waiting {
		return
	}
	a.window.After(refreshDelay, func() {
		all := a.changed[repo]
		delete(a.changed, repo)
		switch {
		case a.repoTab(repo) == nil:
		case all:
			a.refresh(repo)
			a.loadWorktrees(repo)
		default:
			a.loadStatus(repo)
		}
	})
}

// followOutside keeps the window in step with what happens outside it.
func (a *app) followOutside(c *ui.Context) {
	active := c.WindowActive()
	ui.Watch(active.Get, func(front, _ bool) {
		if repo := ui.Untrack(a.activeRepo); front && repo != "" {
			a.refresh(repo)
		}
	})
	followed := ui.NewMemo(func() string {
		if !a.settings.Get().NotifyAgentCommits {
			return ""
		}
		var paths []string
		for _, t := range a.tabs.Get() {
			paths = append(paths, t.Path)
		}
		return strings.Join(paths, "\n")
	})
	var cancel func()
	ui.Effect(func() {
		var paths []string
		if list := followed.Get(); list != "" {
			paths = strings.Split(list, "\n")
		}
		if cancel != nil {
			cancel()
		}
		cancel = c.After(watchDelay, func() {
			// A repository that cannot be followed only goes without notifications.
			a.run(func() { _ = a.b.WatchAgents(paths) }, func() {})
		})
	})
}

// windowActive tells whether the user has Adar in front.
func (a *app) windowActive() bool { return a.window != nil && ui.Untrack(a.window.WindowActive().Get) }

// onAgentEvents notifies the commits and pushes Adar did not make, but those of the tab the user looks at.
func (a *app) onAgentEvents(events []shared.AgentEvent) {
	front := ""
	if a.windowActive() {
		front = a.active.Peek()
	}
	name := func(repo string) string {
		if t := a.repoTab(repo); t != nil {
			return t.Name
		}
		return folderName(repo)
	}
	for _, n := range noticesFor(events, a.settings.Peek(), front, name) {
		// Without notifications there is nobody to tell.
		_ = a.b.NotifyAgent(n)
	}
}

// showAgentWork shows what a commit or push notification was about, in its folder's tab, opened when it has none.
func (a *app) showAgentWork(open shared.AgentOpen) {
	show := func(repo string) {
		// The graph has to be on screen, beside the terminal when only that was showing.
		if ui.Untrack(func() bool { return a.terminalView(repo) == shared.TerminalViewModeTerminal }) {
			a.setTerminalView(repo, shared.TerminalViewModeBoth)
		}
		a.showGraph(repo)
		switch {
		case open.View == shared.AgentViewChanges:
			a.selectRow(repo, selection{Kind: selectWip})
		case open.View == shared.AgentViewCommit && open.SHA != "":
			a.selectRow(repo, selection{Kind: selectCommit, SHA: open.SHA})
		}
	}
	if a.repoTab(open.Path) != nil {
		a.active.Set(open.Path)
		show(open.Path)
		return
	}
	from := a.active.Peek()
	for _, t := range a.tabs.Peek() {
		if t.Path == open.Repo || t.Info.MainWorktree != nil && *t.Info.MainWorktree == open.Repo {
			from = t.Path
			break
		}
	}
	a.openWorktreeThen(from, open.Path, show)
}
