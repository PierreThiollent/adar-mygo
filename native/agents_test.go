package main

import (
	"path"
	"strings"
	"testing"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

// agentCommitFixture describes a commit made in a linked worktree.
func agentCommitFixture() shared.AgentEvent {
	return shared.AgentEvent{Kind: "commit", Path: "/p/claude-rooms", Repo: "/p/booking-web", Branch: strp("claude/hold-rooms"), Commits: []shared.AgentCommit{{SHA: strings.Repeat("b", 40), Subject: "Hold rooms while paying"}}, Files: 4, Agent: strp("Claude")}
}

// agentPushFixture describes the push of one commit.
func agentPushFixture() shared.AgentEvent {
	return shared.AgentEvent{Kind: "push", Path: "/p/landing", Repo: "/p/landing", Branch: strp("master"), IsMain: true, Count: 1, Upstream: "origin/master", Subject: "Fix hero spacing"}
}

// firstAgentNotice reports a missing notice without stopping unrelated checks.
func firstAgentNotice(t *testing.T, e shared.AgentEvent, s shared.AppSettings) shared.AgentNotice {
	t.Helper()
	ns := noticesFor([]shared.AgentEvent{e}, s, "", path.Base)
	if len(ns) == 0 {
		t.Error("missing notice")
		return shared.AgentNotice{}
	}
	return ns[0]
}

// TestNoticesFor covers noticesFor.
func TestNoticesFor(t *testing.T) {
	t.Run("tells what an agent committed, except Adar’s own work and the folder in front", func(t *testing.T) {
		c := agentCommitFixture()
		settings := shared.DefaultSettings
		eq(t, "commit", noticesFor([]shared.AgentEvent{c}, settings, "", path.Base), []shared.AgentNotice{{Title: "Committed to claude/hold-rooms", Subtitle: "booking-web · claude-rooms · with Claude", Body: "Hold rooms while paying · 4 files", Open: shared.AgentOpen{Path: c.Path, Repo: c.Repo, View: "commit", SHA: strings.Repeat("b", 40)}}})
		three := c
		three.Files = 1
		three.Commits = nil
		for _, n := range []string{"1", "2", "3"} {
			three.Commits = append(three.Commits, shared.AgentCommit{SHA: strings.Repeat(n, 40), Subject: "Commit " + n})
		}
		eq(t, "three", firstAgentNotice(t, three, settings).Body, "Commit 1 and 2 more · 1 file")
		own := c
		own.Own = true
		eq(t, "own", len(noticesFor([]shared.AgentEvent{own}, settings, "", path.Base)), 0)
		eq(t, "front", len(noticesFor([]shared.AgentEvent{c}, settings, c.Path, path.Base)), 0)
		settings.NotifyAgentCommits = false
		eq(t, "disabled", len(noticesFor([]shared.AgentEvent{c}, settings, "", path.Base)), 0)
	})
	t.Run("says which branch was pushed and where: the tab group, the repository once, a folder only when it adds something", func(t *testing.T) {
		p := agentPushFixture()
		s := shared.DefaultSettings
		grouped := s
		grouped.TabGroups = []shared.TabGroup{{ID: "g1", Name: "Basoa", Color: "fern", Repos: []string{"/p/landing"}}}
		eq(t, "push", noticesFor([]shared.AgentEvent{p}, grouped, "", path.Base), []shared.AgentNotice{{Title: "Pushed 1 commit to origin/master", Subtitle: "Basoa › landing", Body: "Fix hero spacing", Open: shared.AgentOpen{Path: p.Path, Repo: p.Repo, View: "changes"}}})
		p.Count = 3
		n := firstAgentNotice(t, p, s)
		eq(t, "title", n.Title, "Pushed 3 commits to origin/master")
		eq(t, "subtitle", n.Subtitle, "landing")
		eq(t, "body", n.Body, "Fix hero spacing and 2 more")
		p.Count = 0
		p.Subject = ""
		n = firstAgentNotice(t, p, s)
		eq(t, "first push", n.Title, "Pushed to origin/master")
		eq(t, "empty", n.Body, "")
		p = agentPushFixture()
		p.Own = true
		eq(t, "own", len(noticesFor([]shared.AgentEvent{p}, s, "", path.Base)), 0)
		p = agentPushFixture()
		p.Path = "/p/claude-rooms"
		p.IsMain = false
		p.Branch = strp("claude/hold-rooms")
		p.Upstream = "origin/claude/hold-rooms"
		p.Agent = strp("Claude")
		n = firstAgentNotice(t, p, grouped)
		eq(t, "linked", n.Title, "Pushed 1 commit to origin/claude/hold-rooms")
		eq(t, "folder", n.Subtitle, "Basoa › landing · claude-rooms · with Claude")
		p.Path = "/p/hotfix"
		p.Branch = strp("hotfix")
		p.Agent = nil
		eq(t, "same folder", firstAgentNotice(t, p, s).Subtitle, "landing")
		c := agentCommitFixture()
		c.Branch = nil
		c.Agent = nil
		n = firstAgentNotice(t, c, s)
		eq(t, "detached", n.Title, "Committed in claude-rooms")
		eq(t, "repository", n.Subtitle, "booking-web")
	})
	t.Run("makes one notification of more than three", func(t *testing.T) {
		a := agentCommitFixture()
		b, c := a, a
		b.Path = "/p/b"
		c.Path = "/p/c"
		eq(t, "combined", noticesFor([]shared.AgentEvent{a, b, c, agentPushFixture()}, shared.DefaultSettings, "", path.Base), []shared.AgentNotice{{Title: "4 commits and pushes while you were away", Subtitle: "booking-web and landing", Body: "3 committed, 1 pushed", Open: shared.AgentOpen{Path: a.Path, Repo: a.Repo, View: "changes"}}})
	})
}
