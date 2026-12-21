package main

// The pull requests the window shows (src/renderer/src/components/pulls/pullStore.ts): the hosting services'
// sign-ins and each repository's pull requests, read when a repository is shown, after each fetch and in the
// background, at most once a minute unless forced. Nothing is asked while they are off for a repository's service.

import (
	"maps"
	"time"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
	"github.com/egoist/mygo/ui"
)

// pullsStale is how long a repository's pull requests are kept before they are asked for again.
const pullsStale = time.Minute

// pullsRetry is how long after a failed reading the pull requests are asked for again, unless asked for by the user.
const pullsRetry = 3 * time.Minute

// pullsBackgroundTicks is how many of the clock's minutes go by between two readings of every open repository's
// pull requests (Electron's BACKGROUND_MS).
const pullsBackgroundTicks = 3

// repoPulls is what is known of a repository's pull requests.
type repoPulls struct {
	Data        *shared.RepoPullRequests
	Historical  map[int]shared.PullRequest
	HistoryData *shared.RepoPullRequests
	// Error says why the last reading failed; the last list is kept.
	Error   string
	Loading bool
	At      time.Time
}

// pullConnections are the hosting services' sign-ins, nil until read.
type pullConnections struct {
	Github    *shared.GithubConnection
	Bitbucket *shared.BitbucketConnections
	Gitlab    *shared.GitlabConnections
	Azure     *shared.AzureConnections
}

// knownServersOf are the servers pull requests are on for, from the settings.
func knownServersOf(st shared.AppSettings) shared.KnownServers {
	return shared.KnownServers{Bitbucket: st.BitbucketServers, Gitlab: st.GitlabServers, Github: st.GithubServers}
}

// repoHosting is where a repository's pull requests live: its remote on a supported service.
func repoHosting(info shared.RepoInfo, servers shared.KnownServers) (shared.HostingRemote, bool) {
	remotes := make([]shared.RemoteURL, 0, len(info.Remotes))
	for _, r := range info.Remotes {
		url := r.FetchURL
		if url == "" {
			url = r.PushURL
		}
		remotes = append(remotes, shared.RemoteURL{Name: r.Name, URL: url})
	}
	return shared.PickHostingRemote(remotes, servers, "")
}

// hostingOn reports whether pull requests are on for h's service (and, for servers, for h's server).
func hostingOn(h shared.HostingRemote, c pullConnections) bool {
	switch h.Provider {
	case shared.HostingProviderGithub:
		if c.Github == nil {
			return false
		}
		if h.Server != "" {
			for _, s := range c.Github.Servers {
				if s.URL == h.Server {
					return true
				}
			}
			return false
		}
		return c.Github.Method != nil
	case shared.HostingProviderGitlab:
		if c.Gitlab != nil {
			for _, s := range c.Gitlab.Servers {
				if s.URL == h.Server {
					return true
				}
			}
		}
	case shared.HostingProviderAzure:
		if c.Azure != nil {
			for _, o := range c.Azure.Organizations {
				if o.URL == h.Server {
					return true
				}
			}
		}
	case shared.HostingProviderBitbucketCloud:
		return c.Bitbucket != nil && c.Bitbucket.Cloud != nil
	case shared.HostingProviderBitbucketServer:
		if c.Bitbucket != nil {
			for _, s := range c.Bitbucket.Servers {
				if s.URL == h.Server {
					return true
				}
			}
		}
	}
	return false
}

// anyPullsOn reports whether pull requests are on for at least one service or server.
func anyPullsOn(c pullConnections) bool {
	return c.Github != nil && (c.Github.Method != nil || len(c.Github.Servers) > 0) ||
		c.Gitlab != nil && len(c.Gitlab.Servers) > 0 ||
		c.Bitbucket != nil && (c.Bitbucket.Cloud != nil || len(c.Bitbucket.Servers) > 0) ||
		c.Azure != nil && len(c.Azure.Organizations) > 0
}

// pullsOnFor reports whether pull requests are on for an open repository.
func (a *app) pullsOnFor(path string) bool {
	for _, t := range a.tabs.Get() {
		if t.Path == path {
			h, ok := repoHosting(t.Info, knownServersOf(a.settings.Get()))
			return ok && hostingOn(h, a.conns.Get())
		}
	}
	return false
}

// loadConnections reads the hosting services' sign-ins.
func (a *app) loadConnections() {
	var c pullConnections
	a.run(func() {
		if gh, err := a.b.GithubConnection(shared.GithubConnectionOptions{}); err == nil {
			c.Github = &gh
		}
		if bb, err := a.b.BitbucketConnections(); err == nil {
			c.Bitbucket = &bb
		}
		if gl, err := a.b.GitlabConnections(shared.GitlabConnectionsOptions{}); err == nil {
			c.Gitlab = &gl
		}
		if az, err := a.b.AzureConnections(); err == nil {
			c.Azure = &az
		}
	}, func() { a.conns.Set(c) })
}

// setConnections takes the sign-ins a dialog changed: the lists read under other sign-ins go.
func (a *app) setConnections(c pullConnections) {
	a.conns.Set(c)
	a.pulls.Set(map[string]repoPulls{})
}

// loadPulls reads a repository's pull requests, unless they are off for it, one reading runs, or (unless forced)
// the last one is fresh.
func (a *app) loadPulls(repo string, force bool) {
	if a.pullsLoading[repo] || !ui.Untrack(func() bool { return a.pullsOnFor(repo) }) {
		return
	}
	prev, had := a.pulls.Peek()[repo]
	// A failed reading is not tried again at once either: a service that said "rate limit" is let be a moment.
	wait := pullsStale
	if prev.Error != "" {
		wait = pullsRetry
	}
	if !force && had && time.Since(prev.At) < wait {
		return
	}
	patch := func(f func(*repoPulls)) {
		m := maps.Clone(a.pulls.Peek())
		p := m[repo]
		f(&p)
		m[repo] = p
		a.pulls.Set(m)
	}
	a.pullsLoading[repo] = true
	patch(func(p *repoPulls) { p.Loading = true })
	var (
		data *shared.RepoPullRequests
		err  error
	)
	a.run(func() { data, err = a.b.PullRequests(repo) }, func() {
		delete(a.pullsLoading, repo)
		patch(func(p *repoPulls) {
			p.Loading, p.At = false, time.Now()
			if err != nil {
				// Keep the last list; the panel says why it is not fresh.
				p.Error = shared.DescribeError(err)
				return
			}
			p.Data, p.Error = data, ""
		})
		if err == nil && data != nil {
			a.noticePulls(repo, *data, prev.Data == nil)
		}
		if err != nil && codeOfErr(err) == shared.CodeAuthFailed {
			a.loadConnections()
		}
	})
}

// pullIndexFor is an open repository's pull requests by branch.
func (a *app) pullIndexFor(repo string) (pullIndex, *shared.RepoPullRequests) {
	data := a.pulls.Get()[repo].Data
	var refs *shared.RefsResult
	if r, ok := a.refs.Get()[repo]; ok {
		refs = &r
	}
	return indexPulls(data, refs), data
}

// pullForPills is the pull request of the first of a row's branches that has one.
func pullForPills(index pullIndex, pills []pill) *shared.PullRequest {
	for _, p := range pills {
		if p.Kind != pillBranch && p.Kind != pillRemote {
			continue
		}
		if pr := pullForRef(index, p.Ref); pr != nil {
			return pr
		}
		for _, r := range p.Remotes {
			if pr := pullForRef(index, r); pr != nil {
				return pr
			}
		}
	}
	return nil
}

// syncPulls keeps the active repository's pull requests fresh, and every open one's in the background.
func (a *app) syncPulls() {
	a.loadConnections()
	type key struct {
		path string
		on   bool
	}
	ui.Watch(func() key {
		p := a.active.Get()
		return key{p, a.pullsOnFor(p)}
	}, func(k, _ key) {
		if k.on {
			a.loadPulls(k.path, false)
		}
	})
	// A new fetch forces a reading.
	ui.Watch(func() time.Time { return a.fetchedAt.Get()[a.active.Get()] }, func(at, before time.Time) {
		if !at.IsZero() && at != before {
			a.loadPulls(a.active.Peek(), true)
		}
	})
	ticks := 0
	ui.Watch(a.now.Get, func(_, _ time.Time) {
		if ticks++; ticks%pullsBackgroundTicks != 0 {
			return
		}
		for _, t := range a.tabs.Peek() {
			a.loadPulls(t.Path, false)
		}
	})
}

// sidebarPullsFor is what the left panel's pull request section shows of an open repository: nothing without a
// supported remote or before the sign-ins are known, a prompt while they are off, else its open pull requests.
func (a *app) sidebarPullsFor(t openTab) *sidebarPulls {
	h, ok := repoHosting(t.Info, knownServersOf(a.settings.Get()))
	c := a.conns.Get()
	if !ok || !hostingKnown(h, c) {
		return nil
	}
	title := capitalPullNoun(h.Provider, true)
	if !hostingOn(h, c) {
		return &sidebarPulls{state: "off", provider: shared.ProviderNames[h.Provider], title: title}
	}
	st := a.pulls.Get()[t.Path]
	switch {
	case st.Data != nil:
		var refs *shared.RefsResult
		if r, ok := a.refs.Get()[t.Path]; ok {
			refs = &r
		}
		return &sidebarPulls{state: "on", pulls: indexPulls(st.Data, refs).open, title: title}
	case st.Error != "":
		return &sidebarPulls{state: "error", message: st.Error, title: title}
	}
	return &sidebarPulls{state: "loading", title: title}
}

// hostingKnown reports whether the sign-ins of h's service were read.
func hostingKnown(h shared.HostingRemote, c pullConnections) bool {
	switch h.Provider {
	case shared.HostingProviderGithub:
		return c.Github != nil
	case shared.HostingProviderAzure:
		return c.Azure != nil
	case shared.HostingProviderGitlab:
		return c.Gitlab != nil
	}
	return c.Bitbucket != nil
}
